package archcheck

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var goRoots = []string{"internal", "main.go", "cmd"}

var businessCoreImports = map[string]bool{
	"frthink/internal/core/distill":  true,
	"frthink/internal/core/enhance":  true,
	"frthink/internal/core/prompts":  true,
	"frthink/internal/core/revision": true,
	"frthink/internal/core/roleplay": true,
	"frthink/internal/core/workflow": true,
}

var reactiveLabels = []string{
	"ui.NewStore",
	"ui.ForStore",
	"ui.NewMemo",
	"ui.NewSelector",
	"ui.DialogFor",
	"ui.Watch",
}

var reactiveNames = map[string]string{
	"NewStore":    "ui.NewStore",
	"ForStore":    "ui.ForStore",
	"NewMemo":     "ui.NewMemo",
	"NewMemoFunc": "ui.NewMemo",
	"NewSelector": "ui.NewSelector",
	"DialogFor":   "ui.DialogFor",
	"Watch":       "ui.Watch",
}

type oversizeFile struct {
	Path  string
	Lines int
}

type scanData struct {
	metrics   map[string]int
	reactive  map[string]int
	oversized []oversizeFile
	imports   map[string][]string
}

type parsedFile struct {
	file  *ast.File
	lines int
}

type projectScanner struct {
	root   string
	fset   *token.FileSet
	parsed map[string]*parsedFile
}

func newProjectScanner(root string) *projectScanner {
	return &projectScanner{
		root:   root,
		fset:   token.NewFileSet(),
		parsed: make(map[string]*parsedFile),
	}
}

func (s *projectScanner) parse(path string) (*parsedFile, error) {
	if cached, ok := s.parsed[path]; ok {
		return cached, nil
	}
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	file, err := parser.ParseFile(s.fset, path, source, parser.SkipObjectResolution)
	if err != nil {
		rel, relErr := filepath.Rel(s.root, path)
		if relErr == nil {
			return nil, fmt.Errorf("%s: %w", filepath.ToSlash(rel), err)
		}
		return nil, err
	}
	parsed := &parsedFile{file: file, lines: lineCount(source)}
	s.parsed[path] = parsed
	return parsed, nil
}

func lineCount(source []byte) int {
	if len(source) == 0 {
		return 0
	}
	lines := bytes.Count(source, []byte{'\n'})
	if source[len(source)-1] != '\n' {
		lines++
	}
	return lines
}

func isGoFile(path string, tests bool) bool {
	name := filepath.Base(path)
	if filepath.Ext(name) != ".go" {
		return false
	}
	return strings.HasSuffix(name, "_test.go") == tests
}

func collectGoFiles(path string, recursive, tests bool) ([]string, error) {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		if isGoFile(path, tests) {
			return []string{path}, nil
		}
		return nil, nil
	}
	var files []string
	err = filepath.WalkDir(path, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if current != path && !recursive {
				return fs.SkipDir
			}
			return nil
		}
		if isGoFile(current, tests) {
			files = append(files, current)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	return files, nil
}

func relativePath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

func astImports(file *ast.File) []string {
	imports := make([]string, 0, len(file.Imports))
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err == nil {
			imports = append(imports, path)
		}
	}
	return imports
}

func unwrapParen(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok {
			return expr
		}
		expr = paren.X
	}
}

func namedType(expr ast.Expr) string {
	for {
		switch typed := unwrapParen(expr).(type) {
		case *ast.Ident:
			return typed.Name
		case *ast.IndexExpr:
			expr = typed.X
		case *ast.IndexListExpr:
			expr = typed.X
		default:
			return ""
		}
	}
}

func isPointerTo(expr ast.Expr, name string) bool {
	star, ok := unwrapParen(expr).(*ast.StarExpr)
	return ok && namedType(star.X) == name
}

func hasPointerReceiver(decl *ast.FuncDecl, name string) bool {
	if decl.Recv == nil || len(decl.Recv.List) == 0 {
		return false
	}
	return isPointerTo(decl.Recv.List[0].Type, name)
}

func paramsContainApp(params *ast.FieldList) bool {
	for _, field := range params.List {
		if isPointerTo(field.Type, "App") {
			return true
		}
	}
	return false
}

func isFuncType(expr ast.Expr) bool {
	_, ok := unwrapParen(expr).(*ast.FuncType)
	return ok
}

func countStructAppBackrefs(st *ast.StructType) int {
	total := 0
	for _, field := range st.Fields.List {
		if !isPointerTo(field.Type, "App") {
			continue
		}
		if len(field.Names) == 0 {
			total++
			continue
		}
		total += len(field.Names)
	}
	return total
}

type appFileMetrics struct {
	appMethods       int
	sessionMethods   int
	invalidates      int
	llmCalls         int
	storeCalls       int
	appBackrefs      int
	sessionAppParams int
	reactive         map[string]int
}

func countAppFile(file *ast.File) appFileMetrics {
	out := appFileMetrics{reactive: make(map[string]int)}
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.StructType:
			out.appBackrefs += countStructAppBackrefs(typed)
		case *ast.FuncDecl:
			if hasPointerReceiver(typed, "App") {
				out.appMethods++
			}
			if hasPointerReceiver(typed, "Session") {
				out.sessionMethods++
				if paramsContainApp(typed.Type.Params) {
					out.sessionAppParams++
				}
			}
		case *ast.CallExpr:
			if selector, ok := typed.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "Invalidate" {
				out.invalidates++
			}
		case *ast.SelectorExpr:
			if ident, ok := typed.X.(*ast.Ident); ok {
				switch ident.Name {
				case "llm":
					out.llmCalls++
				case "store":
					out.storeCalls++
				case "ui":
					if label, ok := reactiveNames[typed.Sel.Name]; ok {
						out.reactive[label]++
					}
				}
			} else if inner, ok := typed.X.(*ast.SelectorExpr); ok {
				if ident, ok := inner.X.(*ast.Ident); ok && ident.Name == "a" && inner.Sel.Name == "store" {
					out.storeCalls++
				}
			}
		}
		return true
	})
	return out
}

func countEngineAliases(file *ast.File) int {
	total := 0
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			if typeSpec, ok := spec.(*ast.TypeSpec); ok && typeSpec.Assign.IsValid() {
				total++
			}
		}
	}
	return total
}

func countViewFuncProps(file *ast.File) int {
	total := 0
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok || !strings.HasSuffix(typeSpec.Name.Name, "Props") {
				continue
			}
			st, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				continue
			}
			for _, field := range st.Fields.List {
				if len(field.Names) > 0 && isFuncType(field.Type) {
					total += len(field.Names)
				}
			}
		}
	}
	return total
}

func countTestHygiene(file *ast.File) (int, int) {
	sleeps := 0
	backgrounds := 0
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := selector.X.(*ast.Ident)
		if !ok {
			return true
		}
		switch ident.Name + "." + selector.Sel.Name {
		case "time.Sleep":
			sleeps++
		case "context.Background":
			backgrounds++
		}
		return true
	})
	return sleeps, backgrounds
}

func scanProject(root string) (*scanData, error) {
	scanner := newProjectScanner(root)
	budget, err := loadBudget(root)
	if err != nil {
		return nil, err
	}
	lineLimit, ok := budget["max_file_lines"]
	if !ok {
		lineLimit = 800
	}

	data := &scanData{
		metrics:  make(map[string]int),
		reactive: make(map[string]int),
		imports:  make(map[string][]string),
	}
	for _, label := range reactiveLabels {
		data.reactive[label] = 0
	}

	appFiles, err := collectGoFiles(filepath.Join(root, "internal", "app"), false, false)
	if err != nil {
		return nil, err
	}
	data.metrics["app_files"] = len(appFiles)
	appCoreImports := make(map[string]bool)
	appInternalImports := make(map[string]bool)

	for _, path := range appFiles {
		parsed, err := scanner.parse(path)
		if err != nil {
			return nil, err
		}
		metrics := countAppFile(parsed.file)
		data.metrics["app_methods"] += metrics.appMethods
		data.metrics["session_methods"] += metrics.sessionMethods
		data.metrics["app_invalidates"] += metrics.invalidates
		data.metrics["app_llm_calls"] += metrics.llmCalls
		data.metrics["app_store_calls"] += metrics.storeCalls
		data.metrics["app_backrefs"] += metrics.appBackrefs
		data.metrics["session_app_params"] += metrics.sessionAppParams
		for key, count := range metrics.reactive {
			data.reactive[key] += count
		}
		for _, imp := range astImports(parsed.file) {
			if strings.HasPrefix(imp, "frthink/internal/") {
				appInternalImports[imp] = true
			}
			if businessCoreImports[imp] {
				appCoreImports[imp] = true
			}
		}
	}
	data.metrics["app_business_core_imports"] = len(appCoreImports)
	data.metrics["app_internal_imports"] = len(appInternalImports)

	engineFiles, err := collectGoFiles(filepath.Join(root, "internal", "engine"), true, false)
	if err != nil {
		return nil, err
	}
	for _, path := range engineFiles {
		parsed, err := scanner.parse(path)
		if err != nil {
			return nil, err
		}
		data.metrics["engine_reexport_aliases"] += countEngineAliases(parsed.file)
	}

	viewRoot := filepath.Join(root, "internal", "app")
	entries, err := os.ReadDir(viewRoot)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasSuffix(entry.Name(), "view") {
			continue
		}
		files, err := collectGoFiles(filepath.Join(viewRoot, entry.Name()), true, false)
		if err != nil {
			return nil, err
		}
		for _, path := range files {
			parsed, err := scanner.parse(path)
			if err != nil {
				return nil, err
			}
			data.metrics["view_func_props"] += countViewFuncProps(parsed.file)
		}
	}

	testFiles, err := collectGoFiles(root, false, true)
	if err != nil {
		return nil, err
	}
	for _, rootName := range []string{"internal", "cmd"} {
		files, err := collectGoFiles(filepath.Join(root, rootName), true, true)
		if err != nil {
			return nil, err
		}
		testFiles = append(testFiles, files...)
	}
	for _, path := range testFiles {
		parsed, err := scanner.parse(path)
		if err != nil {
			return nil, err
		}
		sleeps, backgrounds := countTestHygiene(parsed.file)
		data.metrics["test_time_sleep"] += sleeps
		data.metrics["test_context_background"] += backgrounds
	}

	for _, rootName := range goRoots {
		files, err := collectGoFiles(filepath.Join(root, rootName), true, false)
		if err != nil {
			return nil, err
		}
		for _, path := range files {
			parsed, err := scanner.parse(path)
			if err != nil {
				return nil, err
			}
			if parsed.lines > data.metrics["max_file_lines"] {
				data.metrics["max_file_lines"] = parsed.lines
			}
			if parsed.lines > lineLimit {
				data.oversized = append(data.oversized, oversizeFile{
					Path:  relativePath(root, path),
					Lines: parsed.lines,
				})
			}
			data.imports[relativePath(root, path)] = astImports(parsed.file)
		}
	}

	return data, nil
}
