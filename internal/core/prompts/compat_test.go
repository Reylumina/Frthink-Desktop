package prompts

import (
	"strings"
	"testing"
)

// CodePointTail feeds the tail window that the prompt uses for the body, so it has
// to cut by code point rather than by byte: a byte cut would split a Chinese
// character or an emoji and send a replacement character to the model.
func TestCodePointTailCutsWholeCharacters(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		limit int
		want  string
	}{
		{name: "shorter than the limit", text: "雨停了", limit: 10, want: "雨停了"},
		{name: "exactly the limit", text: "雨停了", limit: 3, want: "雨停了"},
		{name: "cuts chinese", text: "雨停在窗外", limit: 3, want: "在窗外"},
		{name: "keeps a surrogate pair whole", text: "图🗺️表", limit: 4, want: "图🗺️表"},
		{name: "zero limit", text: "雨停了", limit: 0, want: ""},
		{name: "negative limit", text: "雨停了", limit: -3, want: ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := CodePointTail(testCase.text, testCase.limit)
			if got != testCase.want {
				t.Fatalf("CodePointTail(%q, %d) = %q, want %q", testCase.text, testCase.limit, got, testCase.want)
			}
			if !strings.HasSuffix(testCase.text, got) && testCase.limit >= 0 {
				t.Fatalf("%q is not a suffix of %q", got, testCase.text)
			}
		})
	}
}

// Prompt bodies embed JSON instructions, so a value carrying a quote, a backslash or
// a control character must be escaped; otherwise the model is handed an instruction
// it cannot parse.
func TestJSONStringEscapesTheCharactersThatBreakADocument(t *testing.T) {
	got := JSONString("他说\"走吧\"\\然后\n换行\t制表\u0007")
	want := `"他说\"走吧\"\\然后\n换行\t制表\u0007"`
	if got != want {
		t.Fatalf("JSONString = %s, want %s", got, want)
	}
	if simple := JSONString("短句"); simple != `"短句"` {
		t.Fatalf("JSONString kept the quotes? %s", simple)
	}
}

// A block that already carries its own heading must not gain a second one, and an
// empty block renders as nothing rather than as a stray heading.
func TestPromptBlockRenderedRespectsItsOwnHeading(t *testing.T) {
	if got := (PromptBlock{Title: "人物", Body: "某人"}).Rendered(); got != "# 人物\n某人" {
		t.Fatalf("rendered = %q", got)
	}
	if got := (PromptBlock{Title: "人物", Body: "# 某人\n说明", HasOwnHeading: true}).Rendered(); got != "# 某人\n说明" {
		t.Fatalf("own heading was doubled: %q", got)
	}
	if got := (PromptBlock{Title: "人物"}).Rendered(); got != "" {
		t.Fatalf("an empty block rendered as %q", got)
	}
}

// The body range label tells the model which part of the manuscript it is
// reading; the wording is part of the prompt parity contract, so it has to stay.
func TestBodyRangeLabels(t *testing.T) {
	if got := FullBodyRange().Label(); strings.TrimSpace(got) == "" {
		t.Fatalf("full range has no label")
	}
	tail := TailBodyRange(1200)
	if tail.Label() == FullBodyRange().Label() {
		t.Fatalf("the tail range reads like the full body")
	}
	if segment := (Segment{Index: 2, Total: 5, Start: 100, End: 200}); segment.Range() != "100"+SegmentRangeSeparator+"200" {
		t.Fatalf("segment range = %q", segment.Range())
	}
	if got := SegmentBody("片段", nil); got != "片段" {
		t.Fatalf("a nil segment wrapped the text: %q", got)
	}
	if got := SegmentBody("片段", &Segment{Index: 2, Total: 5, Start: 0, End: 2}); !strings.Contains(got, "2/5") {
		t.Fatalf("segment body = %q", got)
	}
}

// SourceIDs is what the request snapshot records, so a block that entered the prompt
// has to appear there and a disabled one must not.
func TestSourceIDsListsTheBlocksThatEntered(t *testing.T) {
	assembly := PromptAssembly{
		ProjectID:                   "p1",
		ProjectAssistantInstruction: "本书补充",
		GlobalPreset:                "冷硬",
		ConversationSummary:         "前情",
		Body:                        "正文",
	}
	assembly.Skills = append(assembly.Skills, struct{ ID, Name, Content string }{"s1", "语气", "短句"})
	ids := assembly.SourceIDs()
	joined := strings.Join(ids, ",")
	for _, want := range []string{"preset:global", "skill:s1", "task:writing-pov", "body:authoritative", "summary:conversation:"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %v", want, ids)
		}
	}
	if strings.Contains(joined, "assistant:project:") {
		t.Fatalf("legacy P02 should not be emitted: %v", ids)
	}

	empty := PromptAssembly{}
	if ids := empty.SourceIDs(); len(ids) != 1 || ids[0] != "task:writing-pov" {
		t.Fatalf("an empty assembly should only emit task:writing-pov, got %v", ids)
	}
}
