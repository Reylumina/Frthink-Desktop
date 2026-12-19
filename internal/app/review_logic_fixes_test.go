package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/core/store"
)

func TestRewriteRejectsChangedEditorVersionEvenWhenTextMatches(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("改写版本")
	s := a.session
	s.Editor.Set("hello world")
	s.EditorState.SetSelections(editor.Selection{Anchor: 0, Head: 5})

	a.beginRewrite(s)
	s.Editor.Edit(editor.Edit{Start: 0, End: 0, Text: "hello "})
	a.rewriteResult = "hi"
	a.applyRewrite(s)

	if got := s.Editor.String(); got != "hello hello world" {
		t.Fatalf("manuscript changed after stale version: %q", got)
	}
	if !strings.Contains(a.rewriteError, "选区已失效") {
		t.Fatalf("rewriteError = %q, want stale-selection error", a.rewriteError)
	}
}

func TestWorldRefreshNoAdditionsIsFieldScoped(t *testing.T) {
	payload, err := parseWorldRefresh(
		`{"style_notes":"` + prompts.NoAdditionsMarker + `","plot_events":"新线索"}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	world := models.WorldBook{StyleNotes: "旧文风", PlotOutline: "旧主线"}
	mergeWorldRefresh(&world, payload)
	if world.StyleNotes != "旧文风" {
		t.Fatalf("style notes changed by plot response: %q", world.StyleNotes)
	}
	if world.PlotOutline != "旧主线\n新线索" {
		t.Fatalf("plot outline = %q", world.PlotOutline)
	}

	payload, err = parseWorldRefresh(
		`{"style_notes":"短句","plot_events":"` + prompts.NoAdditionsMarker + `"}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	mergeWorldRefresh(&world, payload)
	if world.StyleNotes != "旧文风\n短句" {
		t.Fatalf("style notes = %q", world.StyleNotes)
	}
	if world.PlotOutline != "旧主线\n新线索" {
		t.Fatalf("plot outline changed by style marker: %q", world.PlotOutline)
	}

	// Legacy callers may still set NoAdditions; it must not suppress a
	// sibling field that carries real text.
	mergeWorldRefresh(&world, worldRefreshPayload{NoAdditions: true, PlotEvents: "后置线索"})
	if !strings.Contains(world.PlotOutline, "后置线索") {
		t.Fatalf("legacy NoAdditions suppressed plot events: %q", world.PlotOutline)
	}

	whole, err := parseWorldRefresh(prompts.NoAdditionsMarker)
	if err != nil || !whole.NoAdditions {
		t.Fatalf("whole-response marker = %+v, err=%v", whole, err)
	}
}

func TestWriteArchiveRollsBackExistingProjectOnFailure(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("原稿")
	if err != nil {
		t.Fatal(err)
	}
	original := models.NewProjectPayload()
	original.Manuscript = "原稿正文"
	if err := st.SavePayload(project.ID, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(st.ProjectDir(project.ID), "source.txt"), 0o755); err != nil {
		t.Fatal(err)
	}

	backup := frarchive.Backup{
		Project:    project,
		Payload:    models.NewProjectPayload(),
		SourceText: "新原文",
		UniverseEntries: []models.UniverseEntry{
			{ID: "failed-entry", Kind: models.UniversePreset, Title: "失败项"},
		},
	}
	backup.Project.Title = "覆盖稿"
	backup.Payload.Manuscript = "覆盖正文"

	shared, imported, err := writeArchive(st, "owner-1", []frarchive.Backup{backup})
	if err == nil {
		t.Fatal("expected source write to fail")
	}
	if imported != 0 || len(shared) != 0 {
		t.Fatalf("failed import counted: imported=%d shared=%+v", imported, shared)
	}

	loaded, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatalf("original payload was not restored: %v", err)
	}
	if loaded.Manuscript != "原稿正文" {
		t.Fatalf("manuscript = %q, want original", loaded.Manuscript)
	}
	projects, err := st.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].Title != "原稿" {
		t.Fatalf("project metadata was not restored: %+v", projects)
	}
}

func TestWriteArchiveSkipsFailedProjectAndItsSharedEntries(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	good := models.NewProject("好书")
	bad := models.NewProject("坏书")
	if err := os.MkdirAll(filepath.Join(st.ProjectDir(bad.ID), "source.txt"), 0o755); err != nil {
		t.Fatal(err)
	}

	backups := []frarchive.Backup{
		{
			Project:         good,
			Payload:         models.NewProjectPayload(),
			UniverseEntries: []models.UniverseEntry{{ID: "good-entry"}},
		},
		{
			Project:         bad,
			Payload:         models.NewProjectPayload(),
			SourceText:      "无法写入",
			UniverseEntries: []models.UniverseEntry{{ID: "bad-entry"}},
		},
	}

	shared, imported, err := writeArchive(st, "owner-1", backups)
	if err == nil {
		t.Fatal("expected second project to fail")
	}
	if imported != 1 || len(shared) != 1 || shared[0].ID != "good-entry" {
		t.Fatalf("imported=%d shared=%+v", imported, shared)
	}
	if exists, err := st.HasPayload(bad.ID); err != nil || exists {
		t.Fatalf("failed new project left a payload: exists=%v err=%v", exists, err)
	}
	if _, err := st.LoadPayload(bad.ID); !errors.Is(err, store.ErrPayloadMissing) {
		t.Fatalf("failed new project LoadPayload err = %v, want ErrPayloadMissing", err)
	}
	projects, err := st.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].ID != good.ID {
		t.Fatalf("projects = %+v, want only the successful book", projects)
	}
}

func TestReaderProgressUsesUTF16Length(t *testing.T) {
	s := &Session{ReaderParagraphs: []models.Paragraph{{Text: "🙂"}}}
	if got := s.ReaderProgressPercent(2); got != 100 {
		t.Fatalf("full progress = %d, want 100", got)
	}
	if got := s.ReaderProgressPercent(1); got != 50 {
		t.Fatalf("half progress = %d, want 50", got)
	}
}

func TestUpdateFallbackReturnsNotFoundOnlyWhenEveryCandidateIs404(t *testing.T) {
	oldMirrors := defaultGitHubMirrors
	t.Cleanup(func() { defaultGitHubMirrors = oldMirrors })

	notFound := httptest.NewServer(http.NotFoundHandler())
	defer notFound.Close()
	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>not json</html>"))
	}))
	defer html.Close()
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()

	src := newGitHubMirrorUpdateSource("")
	defaultGitHubMirrors = []string{notFound.URL + "/?u={url}"}

	if _, err := src.fetchWithFallback(context.Background(), notFound.URL+"/update.json", true); !errors.Is(err, errNoUpdatePublished) {
		t.Fatalf("all-404 error = %v, want errNoUpdatePublished", err)
	}
	if _, err := src.fetchWithFallback(context.Background(), deadURL+"/update.json", true); err == nil || errors.Is(err, errNoUpdatePublished) {
		t.Fatalf("mixed network error = %v, want real failure", err)
	}
	if _, err := src.fetchWithFallback(context.Background(), html.URL+"/update.json", true); err == nil || errors.Is(err, errNoUpdatePublished) {
		t.Fatalf("mixed decode error = %v, want real failure", err)
	}
}

func TestChatProviderAllowsLoopbackWithoutAPIKey(t *testing.T) {
	a := newTestApp(t)
	remote := models.NewProviderSetting(models.ProviderOpenAICompatible)
	remote.BaseURL = "https://api.example.com/v1"
	a.apiKeys[providerKeyAccount(&remote)] = ""
	a.settings.Providers = []models.ProviderSetting{remote}
	a.settings.ActiveProviderID = remote.ID
	if got := a.chatProvider(); got != nil {
		t.Fatalf("remote provider without key was accepted: %+v", got)
	}

	loopback := models.NewProviderSetting(models.ProviderOpenAICompatible)
	loopback.BaseURL = "http://127.0.0.1:11434/v1"
	a.apiKeys[providerKeyAccount(&loopback)] = ""
	a.settings.Providers = []models.ProviderSetting{loopback}
	a.settings.ActiveProviderID = loopback.ID
	if got := a.chatProvider(); got == nil || got.ID != loopback.ID {
		t.Fatalf("loopback provider without key was rejected: %+v", got)
	}
}

func TestLoadPayloadMissingReturnsError(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("缺载荷")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(st.ProjectDir(project.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadPayload(project.ID); !errors.Is(err, store.ErrPayloadMissing) {
		t.Fatalf("LoadPayload missing err = %v, want ErrPayloadMissing", err)
	}
}

func TestCreateBranchRejectsMissingPayload(t *testing.T) {
	a := newTestApp(t)
	project, err := a.store.CreateProject("缺载荷")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(a.store.ProjectDir(project.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}
	a.CreateBranch(project)
	if !strings.Contains(a.lastError, "payload.json 不存在") {
		t.Fatalf("lastError = %q, want missing-payload error", a.lastError)
	}
	projects, err := a.store.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 {
		t.Fatalf("CreateBranch left a partial branch: %+v", projects)
	}
}
