package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const lintBaselineRelPath = "lint_baseline.json"

var complexityFuncPattern = regexp.MustCompile("complexity (\\d+) of func `([^`]+)`")

type golangciIssue struct {
	FromLinter string `json:"FromLinter"`
	Text       string `json:"Text"`
	Pos        struct {
		Filename string `json:"Filename"`
		Line     int    `json:"Line"`
	} `json:"Pos"`
}

type golangciReport struct {
	Issues []golangciIssue `json:"Issues"`
}

type lintFinding struct {
	linter string
	file   string
	name   string
	score  int
	line   int
	text   string
}

func loadLintBaseline(root string) (map[string]map[string]int, error) {
	baseline := map[string]map[string]int{}
	data, err := os.ReadFile(filepath.Join(root, lintBaselineRelPath))
	if errors.Is(err, os.ErrNotExist) {
		return baseline, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", lintBaselineRelPath, err)
	}
	if err := json.Unmarshal(data, &baseline); err != nil {
		return nil, fmt.Errorf("%s: %w", lintBaselineRelPath, err)
	}
	return baseline, nil
}

func saveLintBaseline(root string, baseline map[string]map[string]int) error {
	data, err := json.MarshalIndent(baseline, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, lintBaselineRelPath), append(data, '\n'), 0o644)
}

func normalizeLintPath(root, filename string) string {
	normalized := filepath.ToSlash(filename)
	if filepath.IsAbs(filename) {
		if rel, err := filepath.Rel(root, filename); err == nil {
			normalized = filepath.ToSlash(rel)
		}
	}
	return strings.TrimPrefix(normalized, "./")
}

func parseComplexityFinding(root string, issue golangciIssue) (lintFinding, bool) {
	if issue.FromLinter != "gocognit" && issue.FromLinter != "gocyclo" {
		return lintFinding{}, false
	}
	match := complexityFuncPattern.FindStringSubmatch(issue.Text)
	if len(match) != 3 {
		return lintFinding{}, false
	}
	score := 0
	if _, err := fmt.Sscanf(match[1], "%d", &score); err != nil {
		return lintFinding{}, false
	}
	return lintFinding{
		linter: issue.FromLinter,
		file:   normalizeLintPath(root, issue.Pos.Filename),
		name:   match[2],
		score:  score,
		line:   issue.Pos.Line,
		text:   issue.Text,
	}, true
}

func runGolangciLint(p project, targets []string) (golangciReport, error) {
	if _, err := exec.LookPath("golangci-lint"); err != nil {
		return golangciReport{}, errors.New("golangci-lint is not on PATH")
	}
	tmpDir, err := os.MkdirTemp("", "frthink-lint-*")
	if err != nil {
		return golangciReport{}, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	jsonPath := filepath.Join(tmpDir, "lint.json")
	textPath := filepath.Join(tmpDir, "lint.txt")
	command := []string{
		"golangci-lint", "run",
		"--max-issues-per-linter=0",
		"--max-same-issues=0",
		"--output.json.path", jsonPath,
		"--output.text.path", textPath,
	}
	command = append(command, targets...)
	code, output, err := captureCombined(command, p.root, nil)
	if err != nil {
		return golangciReport{}, err
	}
	data, readErr := os.ReadFile(jsonPath)
	if readErr != nil {
		if code == 0 {
			return golangciReport{}, nil
		}
		return golangciReport{}, fmt.Errorf(
			"golangci-lint exited %d without JSON report: %s", code, strings.TrimSpace(output),
		)
	}
	var report golangciReport
	if err := json.Unmarshal(data, &report); err != nil {
		return golangciReport{}, fmt.Errorf("parse golangci-lint JSON: %w", err)
	}
	if code != 0 && code != 1 {
		return golangciReport{}, fmt.Errorf("golangci-lint exited %d: %s", code, strings.TrimSpace(output))
	}
	return report, nil
}

func evaluateLintBaseline(
	root string,
	report golangciReport,
	baseline map[string]map[string]int,
) (failures, improvements []string) {
	for _, issue := range report.Issues {
		finding, ok := parseComplexityFinding(root, issue)
		if !ok {
			failures = append(failures, fmt.Sprintf(
				"new %s %s:%d %s",
				issue.FromLinter, normalizeLintPath(root, issue.Pos.Filename), issue.Pos.Line, issue.Text,
			))
			continue
		}
		key := finding.file + "|" + finding.name
		ceiling, exists := baseline[finding.linter][key]
		switch {
		case !exists:
			failures = append(failures, fmt.Sprintf(
				"new %s %s:%d %s (%d)",
				finding.linter, finding.file, finding.line, finding.name, finding.score,
			))
		case finding.score > ceiling:
			failures = append(failures, fmt.Sprintf(
				"regressed %s %s:%d %s (%d > baseline %d)",
				finding.linter, finding.file, finding.line, finding.name, finding.score, ceiling,
			))
		case finding.score < ceiling:
			improvements = append(improvements, fmt.Sprintf(
				"%s %s:%d %s (%d -> %d)",
				finding.linter, finding.file, finding.line, finding.name, ceiling, finding.score,
			))
		}
	}
	slices.Sort(failures)
	slices.Sort(improvements)
	return failures, improvements
}

func runLintCheck(p project, targets []string) stepOutcome {
	baseline, err := loadLintBaseline(p.root)
	if err != nil {
		return stepOutcome{passed: false, text: err.Error()}
	}
	report, err := runGolangciLint(p, targets)
	if err != nil {
		return stepOutcome{passed: false, text: err.Error()}
	}
	failures, improvements := evaluateLintBaseline(p.root, report, baseline)
	note := ""
	if len(improvements) > 0 {
		note = fmt.Sprintf(
			"%d complexity improvement(s); run 'go tool frthink lint-tighten' to lock in", len(improvements),
		)
	}
	if len(failures) > 0 {
		text := fmt.Sprintf("lint baseline exceeded (%d finding(s)):\n", len(failures))
		text += strings.Join(failures, "\n")
		return stepOutcome{passed: false, text: text}
	}
	return stepOutcome{passed: true, note: note}
}

func runLintTighten(p project) error {
	report, err := runGolangciLint(p, []string{"./..."})
	if err != nil {
		return err
	}
	baseline := map[string]map[string]int{"gocognit": {}, "gocyclo": {}}
	var unexpected []string
	for _, issue := range report.Issues {
		finding, ok := parseComplexityFinding(p.root, issue)
		if !ok {
			unexpected = append(unexpected, fmt.Sprintf(
				"%s %s:%d %s",
				issue.FromLinter, normalizeLintPath(p.root, issue.Pos.Filename), issue.Pos.Line, issue.Text,
			))
			continue
		}
		baseline[finding.linter][finding.file+"|"+finding.name] = finding.score
	}
	if len(unexpected) > 0 {
		slices.Sort(unexpected)
		return fmt.Errorf(
			"refusing to baseline %d non-complexity finding(s):\n%s",
			len(unexpected), strings.Join(unexpected, "\n"),
		)
	}
	if err := saveLintBaseline(p.root, baseline); err != nil {
		return err
	}
	fmt.Printf(
		"lint baseline tightened: gocognit=%d gocyclo=%d total=%d\n",
		len(baseline["gocognit"]), len(baseline["gocyclo"]), len(baseline["gocognit"])+len(baseline["gocyclo"]),
	)
	return nil
}
