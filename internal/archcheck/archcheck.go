// Package archcheck enforces Frthink's architecture boundaries and coupling ratchets.
package archcheck

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const budgetRelPath = "internal/archcheck/arch_budget.json"

// Options controls an architecture check run.
type Options struct {
	Tighten bool
	Verbose bool
}

var metricOrder = []string{
	"app_files",
	"app_methods",
	"session_methods",
	"app_invalidates",
	"app_llm_calls",
	"app_store_calls",
	"app_backrefs",
	"session_app_params",
	"app_business_core_imports",
	"app_internal_imports",
	"engine_reexport_aliases",
	"view_func_props",
	"test_time_sleep",
	"test_context_background",
	"max_file_lines",
}

type archReport struct {
	metrics        map[string]int
	reactive       map[string]int
	boundaryErrors []string
	ratchetErrors  []string
	improvements   []string
	oversized      []oversizeFile
}

func (r archReport) passed() bool {
	return len(r.boundaryErrors) == 0 && len(r.ratchetErrors) == 0
}

func loadBudget(root string) (map[string]int, error) {
	path := filepath.Join(root, budgetRelPath)
	source, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]int{}, nil
	}
	if err != nil {
		return nil, err
	}
	budget := make(map[string]int)
	if err := json.Unmarshal(source, &budget); err != nil {
		return nil, fmt.Errorf("%s: %w", budgetRelPath, err)
	}
	return budget, nil
}

func saveBudget(root string, budget map[string]int) error {
	data, err := json.MarshalIndent(budget, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(root, budgetRelPath), data, 0o644)
}

func evaluate(root string) (archReport, error) {
	budget, err := loadBudget(root)
	if err != nil {
		return archReport{}, err
	}
	data, err := scanProject(root)
	if err != nil {
		return archReport{}, err
	}
	report := archReport{
		metrics:        data.metrics,
		reactive:       data.reactive,
		boundaryErrors: checkBoundaries(data.imports),
		oversized:      data.oversized,
	}
	for _, key := range slices.Sorted(maps.Keys(budget)) {
		ceiling := budget[key]
		current, ok := data.metrics[key]
		if !ok {
			continue
		}
		switch {
		case current > ceiling:
			report.ratchetErrors = append(report.ratchetErrors,
				fmt.Sprintf("%s: %d exceeds ratchet ceiling %d (+%d)", key, current, ceiling, current-ceiling))
		case key != "max_file_lines" && current < ceiling:
			report.improvements = append(report.improvements,
				fmt.Sprintf("%s: %d -> %d (-%d)", key, ceiling, current, ceiling-current))
		}
	}
	return report, nil
}

func tightenBudget(root string) ([]string, error) {
	budget, err := loadBudget(root)
	if err != nil {
		return nil, err
	}
	data, err := scanProject(root)
	if err != nil {
		return nil, err
	}
	var changes []string
	for _, key := range slices.Sorted(maps.Keys(budget)) {
		if key == "max_file_lines" {
			continue
		}
		ceiling := budget[key]
		current, ok := data.metrics[key]
		if !ok || current >= ceiling {
			continue
		}
		budget[key] = current
		changes = append(changes, fmt.Sprintf("%s: %d -> %d", key, ceiling, current))
	}
	if len(changes) == 0 {
		return nil, nil
	}
	if err := saveBudget(root, budget); err != nil {
		return nil, err
	}
	return changes, nil
}

func formatReport(report archReport) string {
	var lines []string
	if len(report.boundaryErrors) > 0 {
		lines = append(lines, "boundary violations:")
		for _, err := range report.boundaryErrors {
			lines = append(lines, "  "+err)
		}
	}
	if len(report.ratchetErrors) > 0 {
		lines = append(lines, "ratchet regressions:")
		for _, err := range report.ratchetErrors {
			lines = append(lines, "  "+err)
		}
	}
	if len(report.oversized) > 0 {
		lines = append(lines, "oversized production files:")
		for _, file := range report.oversized {
			lines = append(lines, fmt.Sprintf("  %s: %d lines", file.Path, file.Lines))
		}
	}
	hygiene := []string{
		fmt.Sprintf("test_time_sleep=%d", report.metrics["test_time_sleep"]),
		fmt.Sprintf("test_context_background=%d", report.metrics["test_context_background"]),
	}
	lines = append(lines, "test hygiene: "+strings.Join(hygiene, ", "))
	if len(report.improvements) > 0 {
		lines = append(lines, "ratchet improvements (run 'task arch-tighten' to lock in):")
		for _, item := range report.improvements {
			lines = append(lines, "  "+item)
		}
	}
	return strings.Join(lines, "\n")
}

func printSummary(w io.Writer, report archReport) {
	metrics := make([]string, 0, len(metricOrder))
	for _, key := range metricOrder {
		metrics = append(metrics, fmt.Sprintf("%s=%d", key, report.metrics[key]))
	}
	fmt.Fprintf(w, "metrics:  %s\n", strings.Join(metrics, ", "))

	reactive := make([]string, 0, len(reactiveLabels))
	for _, key := range reactiveLabels {
		reactive = append(reactive, fmt.Sprintf("%s=%d", key, report.reactive[key]))
	}
	fmt.Fprintf(w, "reactive: %s\n", strings.Join(reactive, ", "))
}

// Run executes the architecture gate and writes its report to the provided streams.
func Run(root string, opts Options, stdout, stderr io.Writer) int {
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if opts.Tighten {
		changes, err := tightenBudget(absoluteRoot)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if len(changes) == 0 {
			fmt.Fprintln(stdout, "arch budget already tight")
			return 0
		}
		fmt.Fprintln(stdout, "tightened arch budget:")
		for _, change := range changes {
			fmt.Fprintln(stdout, "  "+change)
		}
		return 0
	}

	report, err := evaluate(absoluteRoot)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if opts.Verbose || !report.passed() {
		printSummary(stdout, report)
	}
	if body := formatReport(report); body != "" {
		fmt.Fprintln(stdout, body)
	}
	if !report.passed() {
		return 1
	}
	fmt.Fprintln(stdout, "arch gate passed")
	return 0
}

// Imports returns production Go file imports collected by the AST scanner.
func Imports(root string) (map[string][]string, error) {
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	data, err := scanProject(absoluteRoot)
	if err != nil {
		return nil, err
	}
	return data.imports, nil
}
