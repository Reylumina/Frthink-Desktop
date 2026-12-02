package narrative

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The prompt is the iOS text, byte for byte. The goldens in testdata were taken from
// `ConsistencyCheckWorkflow.buildMessages`; the user template keeps Swift's interpolation
// markers so the section layout is compared as well as the words.
func TestTheConsistencyPromptMatchesTheIOSText(t *testing.T) {
	system, err := os.ReadFile(filepath.Join("testdata", "consistency-system.txt"))
	if err != nil {
		t.Fatal(err)
	}
	template, err := os.ReadFile(filepath.Join("testdata", "consistency-user.txt"))
	if err != nil {
		t.Fatal(err)
	}
	messages := BuildConsistencyMessages("TAIL", nil, nil, nil)
	if messages[0].Content != string(system) {
		t.Fatalf("the system prompt differs from iOS:\nwant %q\ngot  %q", string(system), messages[0].Content)
	}
	want := strings.NewReplacer(
		`\(charContext)`, "（暂无角色卡）",
		`\(threadContext)`, "（暂无未决伏笔）",
		`\(historyContext)`, "（无额外历史片段）",
		`\(tailExcerpt)`, "TAIL",
	).Replace(string(template))
	if messages[1].Content != want {
		t.Fatalf("the user prompt differs from iOS:\nwant %q\ngot  %q", want, messages[1].Content)
	}
}
