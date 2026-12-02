package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// styleTestBook is a manuscript long enough for five exemplar windows, with its
// paragraphs numbered so a wrong passage is recognizable.
func styleTestBook() string {
	lines := make([]string, 0, 40)
	for index := 0; index < 40; index++ {
		lines = append(lines, fmt.Sprintf("第%d段。雨落在铁皮屋顶上，声音一阵密一阵疏。他数着木梁上的水痕，等她开口。", index+1)+
			"“你回来了。”她说。他没有回答，只把湿透的外衣挂在门后。")
	}
	return strings.Join(lines, "\n\n")
}

// styleTestServer answers the two requests the flow makes: the guide, and one
// register label per passage it was sent.
func styleTestServer(t *testing.T, guide string) (*httptest.Server, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	var guideCalls, labelCalls atomic.Int32
	passagePattern := regexp.MustCompile(`(?m)^\[\d+\]$`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var request struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.Unmarshal(body, &request)
		user := ""
		for _, message := range request.Messages {
			if message.Role == "user" {
				user = message.Content
			}
		}
		content := ""
		switch {
		case strings.Contains(string(body), "450 字以内"):
			guideCalls.Add(1)
			content = guide
		case strings.Contains(string(body), "语域标签"):
			labelCalls.Add(1)
			count := len(passagePattern.FindAllString(user, -1))
			lines := make([]string, 0, count)
			for index := 0; index < count; index++ {
				lines = append(lines, fmt.Sprintf("[场景:对白｜节奏:中｜对白:高] 第%d段用停顿推进试探。", index+1))
			}
			content = strings.Join(lines, "\n")
		}
		encoded, _ := json.Marshal(content)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%s},"finish_reason":"stop"}]}`, encoded)
	}))
	t.Cleanup(server.Close)
	return server, &guideCalls, &labelCalls
}

// styleTestApp builds an app whose active provider answers from server.
func styleTestApp(t *testing.T, server *httptest.Server) *App {
	t.Helper()
	a := newTestApp(t)
	a.NewProject("花名")
	a.session.Editor.Set(styleTestBook())
	a.SaveAll()
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = server.URL
	provider.Model = "test-model"
	provider.MaxTokens = 1024
	a.settings.Providers = []models.ProviderSetting{provider}
	a.settings.ActiveProviderID = provider.ID
	a.settings.OwnerID = "test-owner"
	a.apiKeys[provider.ID] = "test-key"
	return a
}

func styleLibraryFor(a *App, projectID string) (models.CorpusLibrary, bool) {
	for _, library := range a.settings.CorpusLibraries {
		if library.ProjectID != nil && *library.ProjectID == projectID {
			return library, true
		}
	}
	return models.CorpusLibrary{}, false
}

func TestStyleDistillWritesTheGuideAndTheSamples(t *testing.T) {
	guide := "节奏与对白基线\n短句为主，对白夹在动作之间。\n\n核心笔法\n器物先行，情绪后置。\n\n本书应避开的写法\n避免成段心理独白。"
	server, guideCalls, labelCalls := styleTestServer(t, guide)
	a := styleTestApp(t, server)

	a.startStyleDistill(a.session, false)
	waitFor(t, "style distillation", func() bool { return !a.styleDistillBusy.Load() })

	if got := strings.TrimSpace(a.session.Payload.World.StyleTemplate); got != guide {
		t.Fatalf("the style template reads %q", got)
	}
	if guideCalls.Load() != 1 || labelCalls.Load() != 1 {
		t.Fatalf("the run made %d guide and %d label requests", guideCalls.Load(), labelCalls.Load())
	}

	library, ok := styleLibraryFor(a, a.session.Project.ID)
	if !ok {
		t.Fatalf("no library was written for the book: %+v", a.settings.CorpusLibraries)
	}
	if library.Name != "本书节选 · 花名" {
		t.Fatalf("the library is named %q", library.Name)
	}
	if !library.Enabled || !a.settings.CorpusEnabled {
		t.Fatalf("the samples were written but not enabled")
	}
	expected := len(narrative.SelectExemplarPassages(styleTestBook(), styleDistillExemplars))
	if len(library.Entries) != expected || expected < 3 {
		t.Fatalf("the library holds %d samples against %d selected passages", len(library.Entries), expected)
	}
	for index, entry := range library.Entries {
		if entry.Category != "仿写样本" {
			t.Fatalf("sample %d is filed as %q", index+1, entry.Category)
		}
		if entry.Source != fmt.Sprintf("distill-%d", index+1) {
			t.Fatalf("sample %d comes from %q", index+1, entry.Source)
		}
		if !strings.HasPrefix(entry.Title, "[场景:对白｜节奏:中｜对白:高]") {
			t.Fatalf("sample %d is titled %q", index+1, entry.Title)
		}
		if !strings.Contains(entry.Text, "雨落在铁皮屋顶上") {
			t.Fatalf("sample %d does not hold manuscript text", index+1)
		}
	}

	preserved := a.session.NarrativeState.PreservedStyle
	if preserved.StyleTemplate != guide || preserved.CentroidExemplar == nil {
		t.Fatalf("the preserved style was not updated: %+v", preserved)
	}
	if len(preserved.Exemplars) != len(library.Entries) {
		t.Fatalf("the preserved style holds %d exemplars against %d", len(preserved.Exemplars), len(library.Entries))
	}
	if !a.toastShown(fmt.Sprintf("已提炼仿写模板，并写入 %d 段示例片段", len(library.Entries))) {
		t.Fatalf("the run reported %q", a.toast)
	}
	if a.styleDistill == "" {
		t.Fatalf("the row keeps no status after the run")
	}
}

func TestStyleDistillKeepsAnExistingGuideUnlessAskedToFuse(t *testing.T) {
	server, guideCalls, labelCalls := styleTestServer(t, "新规范")
	a := styleTestApp(t, server)
	a.session.Payload.World.StyleTemplate = "旧规范"

	a.startStyleDistill(a.session, false)
	waitFor(t, "style distillation", func() bool { return !a.styleDistillBusy.Load() })

	if got := a.session.Payload.World.StyleTemplate; got != "旧规范" {
		t.Fatalf("a run without a refresh replaced the guide with %q", got)
	}
	if guideCalls.Load() != 0 || labelCalls.Load() != 1 {
		t.Fatalf("the run made %d guide and %d label requests", guideCalls.Load(), labelCalls.Load())
	}
	if !a.toastShown(fmt.Sprintf("已更新 %d 段示例片段（已有仿写模板保持不变）",
		len(narrative.SelectExemplarPassages(styleTestBook(), styleDistillExemplars)))) {
		t.Fatalf("the run reported %q", a.toast)
	}
}

func TestStyleDistillFusesWhenAskedAgain(t *testing.T) {
	server, guideCalls, _ := styleTestServer(t, "融合后的规范")
	a := styleTestApp(t, server)
	a.session.Payload.World.StyleTemplate = "旧规范"

	a.startStyleDistill(a.session, true)
	waitFor(t, "style distillation", func() bool { return !a.styleDistillBusy.Load() })

	if guideCalls.Load() != 1 {
		t.Fatalf("a refresh made %d guide requests", guideCalls.Load())
	}
	if got := a.session.Payload.World.StyleTemplate; got != "融合后的规范" {
		t.Fatalf("the guide reads %q after a refresh", got)
	}

	// The library is replaced, not stacked: a second run leaves one library.
	a.startStyleDistill(a.session, true)
	waitFor(t, "style distillation", func() bool { return !a.styleDistillBusy.Load() })
	count := 0
	for _, library := range a.settings.CorpusLibraries {
		if library.ProjectID != nil && *library.ProjectID == a.session.Project.ID {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("two runs left %d libraries for the book", count)
	}
}

func TestStyleDistillRefusesAnEmptyManuscript(t *testing.T) {
	server, guideCalls, _ := styleTestServer(t, "规范")
	a := styleTestApp(t, server)
	a.session.Editor.Set("")
	a.SaveAll()

	a.startStyleDistill(a.session, false)
	if !a.toastShown("当前正文为空，无法提炼文风。") {
		t.Fatalf("an empty book reported %q", a.toast)
	}
	if guideCalls.Load() != 0 {
		t.Fatalf("an empty book still sent %d requests", guideCalls.Load())
	}
}

func TestStyleDistillReportsAFailedGuide(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprint(w, `{"error":{"message":"bad key"}}`)
	}))
	t.Cleanup(server.Close)
	a := styleTestApp(t, server)

	a.startStyleDistill(a.session, false)
	waitFor(t, "style distillation", func() bool { return !a.styleDistillBusy.Load() })

	if !strings.HasPrefix(a.styleDistill, "提炼文风失败：") {
		t.Fatalf("a rejected request reported %q", a.styleDistill)
	}
	if a.session.Payload.World.StyleTemplate != "" {
		t.Fatalf("a failed run wrote a template")
	}
	if _, ok := styleLibraryFor(a, a.session.Project.ID); ok {
		t.Fatalf("a failed run wrote a library")
	}
}
