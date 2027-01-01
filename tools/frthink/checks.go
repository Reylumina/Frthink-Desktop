package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"frthink/internal/archcheck"
)

const failureTailLines = 25

type stepName string

const (
	stepArch         stepName = "arch"
	stepGofumpt      stepName = "gofumpt"
	stepGoVet        stepName = "go vet"
	stepMygoVet      stepName = "mygo vet"
	stepGoBuild      stepName = "go build"
	stepGolangciLint stepName = "golangci-lint"
	stepGoTest       stepName = "go test"
	stepCrossLinux   stepName = "cross linux/amd64"
	stepCrossDarwin  stepName = "cross darwin/arm64"
)

type stepOutcome struct {
	passed bool
	text   string
	note   string
}

type checkStep struct {
	name               stepName
	command            []string
	fixCommand         []string
	env                map[string]string
	outputMeansFailure bool
	needsGo            bool
	runner             func(project) stepOutcome
}

type stepResult struct {
	step    checkStep
	passed  bool
	output  string
	elapsed time.Duration
	note    string
}

func archStep() checkStep {
	return checkStep{
		name:    stepArch,
		needsGo: false,
		runner: func(p project) stepOutcome {
			var output bytes.Buffer
			code := archcheck.Run(p.root, archcheck.Options{Verbose: true}, &output, &output)
			return stepOutcome{passed: code == 0, text: output.String()}
		},
	}
}

func buildChangedSteps(p project, scope changedScope) []checkStep {
	steps := []checkStep{archStep()}
	if !scope.hasGoChanges() {
		return steps
	}
	fmtTargets := scope.goFiles
	if len(fmtTargets) == 0 {
		fmtTargets = p.goRoots()
	}
	lintTargets := scope.goPackages
	if len(lintTargets) == 0 {
		lintTargets = []string{"./..."}
	}
	buildTargets := scope.buildPackages
	if len(buildTargets) == 0 {
		buildTargets = lintTargets
	}
	steps = append(steps,
		checkStep{
			name:               stepGofumpt,
			command:            append([]string{"gofumpt", "-l"}, fmtTargets...),
			fixCommand:         append([]string{"gofumpt", "-w"}, fmtTargets...),
			outputMeansFailure: true,
		},
		checkStep{name: stepGoBuild, command: append([]string{"go", "build"}, buildTargets...)},
	)
	if scope.uiTouched {
		steps = append(steps, checkStep{name: stepMygoVet, command: []string{"mygo", "vet", "."}})
	}
	steps = append(steps,
		checkStep{
			name:   stepGolangciLint,
			runner: func(p project) stepOutcome { return runLintCheck(p, lintTargets) },
		},
		checkStep{name: stepGoTest, command: append([]string{"go", "test"}, buildTargets...)},
	)
	return steps
}

func buildSteps(p project, full, changed bool) ([]checkStep, changedScope, error) {
	if changed {
		scope, err := detectChangedScope(p)
		if err != nil {
			return nil, changedScope{}, err
		}
		return buildChangedSteps(p, scope), scope, nil
	}
	roots := p.goRoots()
	base := []checkStep{
		archStep(),
		{
			name:               stepGofumpt,
			command:            append([]string{"gofumpt", "-l"}, roots...),
			fixCommand:         append([]string{"gofumpt", "-w"}, roots...),
			outputMeansFailure: true,
		},
		{name: stepGoBuild, command: []string{"go", "build", "./..."}},
		{name: stepMygoVet, command: []string{"mygo", "vet", "."}},
		{name: stepGolangciLint, runner: func(p project) stepOutcome { return runLintCheck(p, []string{"./..."}) }},
		{name: stepGoTest, command: []string{"go", "test", "./...", "-count=1"}},
	}
	if !full {
		return base, changedScope{}, nil
	}
	out := []checkStep{
		base[0],
		base[1],
		{name: stepGoVet, command: []string{"go", "vet", "./..."}},
	}
	out = append(out, base[2:]...)
	out = append(out,
		checkStep{
			name:    stepCrossLinux,
			command: []string{"go", "build", "./..."},
			env:     map[string]string{"GOOS": "linux", "GOARCH": "amd64"},
		},
		checkStep{
			name:    stepCrossDarwin,
			command: []string{"go", "build", "./..."},
			env:     map[string]string{"GOOS": "darwin", "GOARCH": "arm64"},
		},
	)
	return out, changedScope{}, nil
}

func selectSteps(steps []checkStep, names []string) ([]checkStep, error) {
	if len(names) == 0 {
		return steps, nil
	}
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}
	var selected []checkStep
	for _, step := range steps {
		match := wanted[string(step.name)]
		if !match && len(step.command) > 0 {
			match = wanted[step.command[0]]
		}
		if match {
			selected = append(selected, step)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("no check matches: %s", strings.Join(names, ", "))
	}
	return selected, nil
}

func addGoBin(p project) error {
	goPath, err := exec.LookPath("go")
	if err != nil {
		return errors.New("go is not on PATH")
	}
	stdout, _, code, err := captureOutput([]string{goPath, "env", "-json", "GOPATH"}, p.root, nil)
	if err == nil && code == 0 {
		var env struct {
			GOPATH string `json:"GOPATH"`
		}
		if json.Unmarshal([]byte(stdout), &env) == nil {
			binDir := filepath.Join(env.GOPATH, "bin")
			if info, statErr := os.Stat(binDir); statErr == nil && info.IsDir() {
				current := os.Getenv("PATH")
				pathValue := binDir
				if current != "" {
					pathValue += string(os.PathListSeparator) + current
				}
				return os.Setenv("PATH", pathValue)
			}
		}
	}
	return nil
}

func runStep(p project, step checkStep, fix bool) stepResult {
	started := time.Now()
	if len(step.command) == 0 {
		outcome := step.runner(p)
		return stepResult{
			step:    step,
			passed:  outcome.passed,
			output:  outcome.text,
			elapsed: time.Since(started),
			note:    outcome.note,
		}
	}
	command := step.command
	if fix && len(step.fixCommand) > 0 {
		command = step.fixCommand
	}
	passed := false
	var text string
	if _, err := exec.LookPath(command[0]); err != nil {
		text = command[0] + " is not on PATH"
	} else {
		code, output, err := captureCombined(command, p.root, step.env)
		if err != nil {
			text = err.Error()
		} else {
			passed = code == 0
			text = output
		}
	}
	if step.outputMeansFailure && (!fix || len(step.fixCommand) == 0) {
		passed = passed && strings.TrimSpace(text) == ""
	}
	return stepResult{step: step, passed: passed, output: text, elapsed: time.Since(started)}
}

func formatStepResult(result stepResult) string {
	seconds := result.elapsed.Seconds()
	if result.passed {
		suffix := ""
		if result.note != "" {
			suffix = "  [" + result.note + "]"
		}
		return fmt.Sprintf("ok   %s (%.1fs)%s", result.step.name, seconds, suffix)
	}
	text := strings.ReplaceAll(result.output, "\r\n", "\n")
	var nonEmpty []string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) != "" {
			nonEmpty = append(nonEmpty, line)
		}
	}
	if len(nonEmpty) > failureTailLines {
		nonEmpty = nonEmpty[len(nonEmpty)-failureTailLines:]
	}
	rendered := fmt.Sprintf("FAIL %s (%.1fs)", result.step.name, seconds)
	if len(nonEmpty) > 0 {
		for i, line := range nonEmpty {
			nonEmpty[i] = "     " + line
		}
		rendered += "\n" + strings.Join(nonEmpty, "\n")
	}
	return rendered
}

func printScope(scope changedScope) {
	if !scope.hasGoChanges() {
		fmt.Println("scope: clean Go tree (skipped Go build/lint/test; use 'task quick' for full run)")
		return
	}
	extra := len(scope.buildPackages) - len(scope.goPackages)
	depNote := ""
	if extra > 0 {
		depNote = fmt.Sprintf(", +%d dependent pkg(s)", extra)
	}
	fmt.Printf(
		"scope: changed (%d Go file(s), %d pkg(s)%s: %s)\n",
		len(scope.goFiles), len(scope.goPackages), depNote, strings.Join(scope.goPackages, " "),
	)
}

type checkOptions struct {
	full     bool
	changed  bool
	failFast bool
	fix      bool
	listOnly bool
	steps    []string
}

type checkInvocation struct {
	options  checkOptions
	exitCode int
	stop     bool
}

func parseCheckInvocation(args []string) checkInvocation {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var options checkOptions
	var noFailFast bool
	fs.BoolVar(&options.full, "full", false, "include go vet and cross-platform builds")
	fs.BoolVar(&options.changed, "changed", false, "only check modified/untracked files and affected packages")
	fs.BoolVar(&options.failFast, "fail-fast", true, "stop after the first failure")
	fs.BoolVar(&noFailFast, "no-fail-fast", false, "continue after failures")
	fs.BoolVar(&options.fix, "fix", false, "format with gofumpt")
	fs.BoolVar(&options.listOnly, "list", false, "list selected checks")
	fs.Func("step", "select one check step by name (repeatable)", func(value string) error {
		options.steps = append(options.steps, value)
		return nil
	})
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return checkInvocation{stop: true}
		}
		return checkInvocation{exitCode: 2, stop: true}
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return checkInvocation{exitCode: 2, stop: true}
	}
	if noFailFast {
		options.failFast = false
	}
	return checkInvocation{options: options}
}

func runCheck(p project, args []string) int {
	invocation := parseCheckInvocation(args)
	if invocation.stop {
		return invocation.exitCode
	}
	options := invocation.options
	allSteps, scope, err := buildSteps(p, options.full, options.changed)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	selected, err := selectSteps(allSteps, options.steps)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if options.listOnly {
		printStepNames(selected)
		return 0
	}
	if options.changed {
		printScope(scope)
	}
	if slices.ContainsFunc(selected, func(step checkStep) bool { return step.needsGo }) {
		if err := addGoBin(p); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return runSelectedSteps(checkExecution{project: p, fix: options.fix, failFast: options.failFast}, selected)
}

func printStepNames(steps []checkStep) {
	for _, step := range steps {
		fmt.Println(step.name)
	}
}

type checkExecution struct {
	project  project
	fix      bool
	failFast bool
}

func runSelectedSteps(run checkExecution, selected []checkStep) int {
	anyFailed := false
	for _, step := range selected {
		result := runStep(run.project, step, run.fix)
		fmt.Println(formatStepResult(result))
		if !result.passed {
			anyFailed = true
			if run.failFast {
				return 1
			}
		}
	}
	if anyFailed {
		return 1
	}
	fmt.Println("all checks passed")
	return 0
}
