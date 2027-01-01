package main

import (
	"reflect"
	"strconv"
	"testing"
)

func TestParseComplexityFinding(t *testing.T) {
	tests := []struct {
		name   string
		issue  golangciIssue
		want   lintFinding
		wantOK bool
	}{
		{
			name: "gocognit relative path",
			issue: complexityIssue(
				"gocognit", "internal\\core\\roleplay\\codec.go", 248, 23, "decodeWorldFlex",
			),
			want: lintFinding{
				linter: "gocognit",
				file:   "internal/core/roleplay/codec.go",
				name:   "decodeWorldFlex",
				score:  23,
				line:   248,
				text:   "cognitive complexity 23 of func `decodeWorldFlex` is high (> 15)",
			},
			wantOK: true,
		},
		{
			name: "gocyclo slash path",
			issue: complexityIssue(
				"gocyclo", "internal/core/store/body.go", 10, 17, "(*Store).Save",
			),
			want: lintFinding{
				linter: "gocyclo",
				file:   "internal/core/store/body.go",
				name:   "(*Store).Save",
				score:  17,
				line:   10,
				text:   "cyclomatic complexity 17 of func `(*Store).Save` is high (> 15)",
			},
			wantOK: true,
		},
		{
			name: "non complexity linter",
			issue: golangciIssue{
				FromLinter: "errcheck",
				Text:       "Error return value is not checked",
			},
			wantOK: false,
		},
		{
			name: "missing score",
			issue: golangciIssue{
				FromLinter: "gocognit",
				Text:       "cognitive complexity of func `x` is high",
			},
			wantOK: false,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, ok := parseComplexityFinding("/repo", testCase.issue)
			if ok != testCase.wantOK {
				t.Fatalf("ok = %v, want %v", ok, testCase.wantOK)
			}
			if ok && !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("finding = %#v, want %#v", got, testCase.want)
			}
		})
	}
}

func TestEvaluateLintBaseline(t *testing.T) {
	baseline := map[string]map[string]int{
		"gocognit": {
			"internal/core/a.go|same":    20,
			"internal/core/a.go|better":  30,
			"internal/core/a.go|missing": 25,
		},
	}
	errIssue := golangciIssue{FromLinter: "errcheck", Text: "unchecked error"}
	errIssue.Pos.Filename = "internal/core/a.go"
	report := golangciReport{Issues: []golangciIssue{
		complexityIssue("gocognit", "internal/core/a.go", 1, 20, "same"),
		complexityIssue("gocognit", "internal/core/a.go", 2, 22, "better"),
		complexityIssue("gocognit", "internal/core/a.go", 3, 26, "missing"),
		complexityIssue("gocognit", "internal/core/a.go", 4, 16, "brandNew"),
		errIssue,
	}}
	failures, improvements := evaluateLintBaseline("/repo", report, baseline)
	wantFailures := []string{
		"new errcheck internal/core/a.go:0 unchecked error",
		"new gocognit internal/core/a.go:4 brandNew (16)",
		"regressed gocognit internal/core/a.go:3 missing (26 > baseline 25)",
	}
	if !reflect.DeepEqual(failures, wantFailures) {
		t.Fatalf("failures = %#v, want %#v", failures, wantFailures)
	}
	wantImprovements := []string{
		"gocognit internal/core/a.go:2 better (30 -> 22)",
	}
	if !reflect.DeepEqual(improvements, wantImprovements) {
		t.Fatalf("improvements = %#v, want %#v", improvements, wantImprovements)
	}
}

func TestLintBaselineRoundTrip(t *testing.T) {
	root := t.TempDir()
	want := map[string]map[string]int{
		"gocognit": {"internal/a.go|fn": 18},
		"gocyclo":  {"internal/b.go|(*T).m": 16},
	}
	if err := saveLintBaseline(root, want); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := loadLintBaseline(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("baseline = %#v, want %#v", got, want)
	}
}

func complexityIssue(linter, file string, line, score int, name string) golangciIssue {
	text := "cognitive complexity "
	if linter == "gocyclo" {
		text = "cyclomatic complexity "
	}
	issue := golangciIssue{
		FromLinter: linter,
		Text:       text + strconv.Itoa(score) + " of func `" + name + "` is high (> 15)",
	}
	issue.Pos.Filename = file
	issue.Pos.Line = line
	return issue
}
