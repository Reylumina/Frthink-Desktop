package corpusview

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Fatalf("untracked signal reads: %v", reads)
	}
	if effects := tt.StaticEffects(); len(effects) > 0 {
		t.Fatalf("static effects: %v", effects)
	}
}

func findFieldByValue(tt *ui.Tester, value string) (ui.AccessInfo, bool) {
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Value == value && info.Bounds.W > 0 && info.Bounds.H > 0 {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func findFieldByPlaceholder(tt *ui.Tester, part string) (ui.AccessInfo, bool) {
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && strings.Contains(info.Placeholder, part) &&
			info.Bounds.W > 0 && info.Bounds.H > 0 {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func deleteButtonCount(tt *ui.Tester) int {
	count := 0
	for _, text := range tt.Texts() {
		if text == "删除" {
			count++
		}
	}
	return count
}

func TestLibraryPickerSelectionEditorAndExtraction(t *testing.T) {
	bookID := "book-1"
	libraries := []models.CorpusLibrary{
		{
			ID: "lib-a", Name: "描写库", Enabled: true, Rules: "只收环境描写",
			Entries: []models.CorpusEntry{{
				ID: "e1", Title: "雨夜", Category: "环境",
				Text: "雨线把路灯拉成细碎的针。", Tags: []string{},
			}},
		},
		{
			ID: "lib-b", Name: "对白库", Enabled: false, Rules: "只收对白",
			ProjectID: &bookID, Entries: []models.CorpusEntry{},
		},
	}
	selected := 0
	extracting := false
	rev := ui.NewSignal[uint64](0)
	libraryName := ui.NewSignal(libraries[0].Name)
	search := ui.NewSignal("")
	entrySelected := ui.NewSignal("")
	tagDrafts := map[string]*TagDraft{}
	newName, newTitle, newCategory, newText, extractDraft := "", "", "", "", ""
	var saves, stopped, filterChanges int
	var createdName, deletedID, confirmPrompt string
	var confirmAccept func()
	var extractLibrary, extractSource, sessionLibrary string

	tt := ui.NewTester(func() {
		Render(Props{
			Rev:            rev,
			Libraries:      func() []models.CorpusLibrary { return libraries },
			Selected:       func() int { return selected },
			LibraryName:    libraryName,
			Search:         search,
			EntrySelected:  entrySelected,
			TagDrafts:      tagDrafts,
			NewLibraryName: &newName,
			NewTitle:       &newTitle,
			NewCategory:    &newCategory,
			NewText:        &newText,
			ExtractDraft:   &extractDraft,
			Extracting:     func() bool { return extracting },
			HasSession:     true,
			OnSave:         func() { saves++ },
			OnSelectLibrary: func(index int) {
				selected = index
				libraryName.Set(libraries[index].Name)
				rev.Set(rev.Peek() + 1)
			},
			OnCreateLibrary: func(name string) { createdName = name },
			OnDeleteLibrary: func(id string) { deletedID = id },
			OnConfirmDelete: func(prompt string, accept func()) {
				confirmPrompt, confirmAccept = prompt, accept
			},
			OnFilterChanged: func() { filterChanges++ },
			OnAddEntry:      func() {},
			OnDeleteEntry:   func(string, string) {},
			OnSelectEntry:   entrySelected.Set,
			OnExtract: func(libraryID, draft string) {
				extractLibrary, extractSource = libraryID, draft
			},
			OnStopExtract:    func() { stopped++ },
			OnExtractSession: func(libraryID string) { sessionLibrary = libraryID },
		})
	}, 1280, 1400)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"语料收集库", "可跨书共用的表达参考，按库启用。", "新建语料库",
		"描写库", "对白库", "全局 · 1 条", "本书 · 0 条",
		"名称", "启用", "筛选规则", "AI 语料提取", "AI 提取片段", "从当前书对话提取",
		"雨夜", "雨线把路灯拉成细碎的针。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("corpus page is missing %q: %q", want, tt.Texts())
		}
	}
	if row, ok := tt.AccessByRole(ui.RoleButton, "描写库"); !ok || !row.Selected {
		t.Fatalf("initial library row = %+v, %v", row, ok)
	}
	nameField, ok := tt.AccessByRole(ui.RoleTextField, "名称")
	if !ok || nameField.Value != "描写库" {
		t.Fatalf("library name field = %+v, %v", nameField, ok)
	}
	if _, ok := findFieldByValue(tt, "只收环境描写"); !ok {
		t.Fatalf("library rules field is missing: %q", tt.Texts())
	}
	if box, ok := tt.AccessByRole(ui.RoleCheckBox, "启用"); !ok || !box.Checked {
		t.Fatalf("library enabled box = %+v, %v", box, ok)
	}

	if err := tt.Click("对白库"); err != nil {
		t.Fatalf("select second library: %v", err)
	}
	tt.Frame()
	nameField, ok = tt.AccessByRole(ui.RoleTextField, "名称")
	if !ok || nameField.Value != "对白库" {
		t.Fatalf("selected library name = %+v, %v", nameField, ok)
	}
	if _, ok := findFieldByValue(tt, "只收对白"); !ok {
		t.Fatalf("selected library rules are missing: %q", tt.Texts())
	}
	if box, ok := tt.AccessByRole(ui.RoleCheckBox, "启用"); !ok || box.Checked {
		t.Fatalf("second library enabled box = %+v, %v", box, ok)
	}

	if err := tt.Focus("名称"); err != nil {
		t.Fatalf("focus library name: %v", err)
	}
	tt.Type("改")
	tt.Frame()
	if libraries[1].Name != "对白库改" || libraryName.Peek() != "对白库改" {
		t.Fatalf("renamed library = %q, signal = %q", libraries[1].Name, libraryName.Peek())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "对白库改"); !ok {
		t.Fatalf("library row did not follow the rename: %q", tt.Texts())
	}
	if saves == 0 {
		t.Fatal("renaming the library did not persist")
	}
	beforeToggle := saves
	if err := tt.Click("启用"); err != nil {
		t.Fatalf("toggle library enabled: %v", err)
	}
	tt.Frame()
	if !libraries[1].Enabled || saves <= beforeToggle {
		t.Fatalf("enabled = %v saves=%d", libraries[1].Enabled, saves)
	}

	if err := tt.Click("删除语料库"); err != nil {
		t.Fatalf("delete library: %v", err)
	}
	if confirmPrompt != "删除「对白库改」？" || confirmAccept == nil || deletedID != "" {
		t.Fatalf("confirm prompt = %q accept=%v deleted=%q", confirmPrompt, confirmAccept != nil, deletedID)
	}
	confirmAccept()
	if deletedID != "lib-b" {
		t.Fatalf("deleted library = %q, want lib-b", deletedID)
	}

	if field, ok := findFieldByPlaceholder(tt, "新语料库名称"); ok {
		tt.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W - 6, Y: field.Bounds.Y + field.Bounds.H/2})
		tt.Type("新库")
		tt.Frame()
	} else {
		t.Fatalf("new library field is missing: %q", tt.Texts())
	}
	if err := tt.Click("新建语料库"); err != nil {
		t.Fatalf("create library: %v", err)
	}
	if createdName != "新库" {
		t.Fatalf("created library name = %q, want 新库", createdName)
	}

	field, ok := findFieldByPlaceholder(tt, "粘贴小说片段")
	if !ok {
		t.Fatalf("corpus extract draft field is missing: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W - 6, Y: field.Bounds.Y + field.Bounds.H/2})
	tt.Type("雨夜片段")
	tt.Frame()
	if err := tt.Click("AI 提取片段"); err != nil {
		t.Fatalf("start extraction: %v", err)
	}
	if extractLibrary != "lib-b" || extractSource != "雨夜片段" {
		t.Fatalf("extract = library %q draft %q", extractLibrary, extractSource)
	}
	extracting = true
	rev.Set(rev.Peek() + 1)
	tt.Frame()
	if !tt.HasText("提取中…") || !tt.HasText("停止提取") {
		t.Fatalf("running extraction did not render: %q", tt.Texts())
	}
	if start, ok := tt.AccessByRole(ui.RoleButton, "提取中…"); !ok || !start.Disabled {
		t.Fatalf("running extract button = %+v, %v", start, ok)
	}
	if _, ok := tt.AccessByRole(ui.RoleProgress, "AI 提取中"); !ok {
		t.Fatalf("running extraction spinner missing: %q", tt.Texts())
	}
	if session, ok := tt.AccessByRole(ui.RoleButton, "从当前书对话提取"); !ok || !session.Disabled {
		t.Fatalf("session extract button = %+v, %v", session, ok)
	}
	if err := tt.Click("停止提取"); err != nil {
		t.Fatalf("stop extraction: %v", err)
	}
	if stopped != 1 {
		t.Fatalf("stop extraction calls = %d, want 1", stopped)
	}
	extracting = false
	rev.Set(rev.Peek() + 1)
	tt.Frame()
	if err := tt.Click("从当前书对话提取"); err != nil {
		t.Fatalf("session extraction: %v", err)
	}
	if sessionLibrary != "lib-b" {
		t.Fatalf("session extraction library = %q, want lib-b", sessionLibrary)
	}
	assertReactiveClean(t, tt)
}

func TestEntriesFilterEditAndDelete(t *testing.T) {
	libraries := []models.CorpusLibrary{{
		ID: "lib-entries", Name: "描写库", Enabled: true,
		Entries: []models.CorpusEntry{
			{
				ID: "e1", Title: "雨夜", Category: "环境",
				Text: "雨线把路灯拉成细碎的针。", Tags: []string{"夜景"},
			},
			{
				ID: "e2", Title: "对白", Category: "口吻",
				Text: "“你先走，别回头。”", Tags: []string{},
			},
		},
	}}
	rev := ui.NewSignal[uint64](0)
	search := ui.NewSignal("")
	entrySelected := ui.NewSignal("e1")
	tagDrafts := map[string]*TagDraft{}
	newTitle, newCategory, newText := "", "", ""
	var saves, filterChanges, added, deletedEntryCount int
	var deletedLibrary, deletedEntryID string

	tt := ui.NewTester(func() {
		Render(Props{
			Rev:           rev,
			Libraries:     func() []models.CorpusLibrary { return libraries },
			Selected:      func() int { return 0 },
			LibraryName:   ui.NewSignal("描写库"),
			Search:        search,
			EntrySelected: entrySelected,
			TagDrafts:     tagDrafts,
			NewTitle:      &newTitle,
			NewCategory:   &newCategory,
			NewText:       &newText,
			Extracting:    func() bool { return false },
			OnSave:        func() { saves++ },
			OnFilterChanged: func() {
				filterChanges++
				selected := entrySelected.Peek()
				filtered := filterEntries(&libraries[0], search.Peek())
				found := false
				for _, index := range filtered {
					if libraries[0].Entries[index].ID == selected {
						found = true
					}
				}
				if !found && len(filtered) > 0 {
					entrySelected.Set(libraries[0].Entries[filtered[0]].ID)
				}
			},
			OnAddEntry: func() { added++ },
			OnDeleteEntry: func(libraryID, entryID string) {
				deletedLibrary, deletedEntryID = libraryID, entryID
				deletedEntryCount++
			},
			OnSelectEntry: entrySelected.Set,
		})
	}, 1280, 1400)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("语料") || !tt.HasText("AI 语料提取") {
		t.Fatalf("corpus cards are missing: %q", tt.Texts())
	}
	if got := deleteButtonCount(tt); got != 2 {
		t.Fatalf("delete buttons before filtering = %d, want 2 (%q)", got, tt.Texts())
	}
	if field, ok := findFieldByValue(tt, "雨夜"); !ok || field.Value != "雨夜" {
		t.Fatalf("active entry title field = %+v, %v", field, ok)
	}
	if _, ok := findFieldByValue(tt, "雨线把路灯拉成细碎的针。"); !ok {
		t.Fatalf("active entry text field is missing: %q", tt.Texts())
	}
	if _, ok := findFieldByValue(tt, "夜景"); !ok {
		t.Fatalf("active entry tags field is missing: %q", tt.Texts())
	}
	if !tt.HasText("对白") {
		t.Fatalf("compact entry row is missing: %q", tt.Texts())
	}

	titleField, _ := findFieldByValue(tt, "雨夜")
	tt.ClickAt(ui.Point{X: titleField.Bounds.X + titleField.Bounds.W - 6, Y: titleField.Bounds.Y + titleField.Bounds.H/2})
	tt.Type("改")
	tt.Frame()
	if libraries[0].Entries[0].Title != "雨夜改" || saves == 0 {
		t.Fatalf("edited title = %q saves=%d", libraries[0].Entries[0].Title, saves)
	}
	tagsField, ok := findFieldByPlaceholder(tt, "标签（逗号分隔")
	if !ok {
		t.Fatalf("tags field is missing: %q", tt.Texts())
	}
	tagsBefore := saves
	tt.ClickAt(ui.Point{X: tagsField.Bounds.X + tagsField.Bounds.W - 6, Y: tagsField.Bounds.Y + tagsField.Bounds.H/2})
	tt.Type("，动作")
	tt.Frame()
	if got := libraries[0].Entries[0].Tags; len(got) != 2 || got[0] != "夜景" || got[1] != "动作" {
		t.Fatalf("edited tags = %q, want [夜景 动作]", got)
	}
	if saves <= tagsBefore {
		t.Fatal("editing tags did not persist")
	}

	if err := tt.Click("对白"); err != nil {
		t.Fatalf("select second entry: %v", err)
	}
	tt.Frame()
	if entrySelected.Peek() != "e2" {
		t.Fatalf("selected entry = %q, want e2", entrySelected.Peek())
	}
	if field, ok := findFieldByValue(tt, "对白"); !ok || field.Value != "对白" {
		t.Fatalf("second entry editor = %+v, %v", field, ok)
	}
	if err := tt.Click("雨夜改"); err != nil {
		t.Fatalf("select first entry: %v", err)
	}
	tt.Frame()
	if entrySelected.Peek() != "e1" {
		t.Fatalf("selected entry = %q, want e1", entrySelected.Peek())
	}

	search.Set("雨线")
	tt.Frame()
	if got := deleteButtonCount(tt); got != 1 {
		t.Fatalf("delete buttons after filtering = %d, want 1 (%q)", got, tt.Texts())
	}
	if !tt.HasText("清除筛选") {
		t.Fatalf("filtered entries are missing the clear action: %q", tt.Texts())
	}
	if err := tt.Click("清除筛选"); err != nil {
		t.Fatalf("clear filter: %v", err)
	}
	tt.Frame()
	if search.Peek() != "" || filterChanges == 0 {
		t.Fatalf("search after clear = %q filterChanges=%d", search.Peek(), filterChanges)
	}
	if got := deleteButtonCount(tt); got != 2 {
		t.Fatalf("delete buttons after clearing = %d, want 2 (%q)", got, tt.Texts())
	}

	newTitle, newCategory, newText = "新增", "环境", "雾从窗缝里渗进来。"
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("add entry: %v", err)
	}
	if added != 1 {
		t.Fatalf("add entry calls = %d, want 1", added)
	}

	if err := tt.Click("删除"); err != nil {
		t.Fatalf("delete entry: %v", err)
	}
	if deletedLibrary != "lib-entries" || deletedEntryID != "e1" || deletedEntryCount != 1 {
		t.Fatalf("deleted = library %q entry %q (%d calls)", deletedLibrary, deletedEntryID, deletedEntryCount)
	}
	assertReactiveClean(t, tt)
}

func TestEmptyLibrariesStillOfferCreation(t *testing.T) {
	var created bool
	newName := ""
	tt := ui.NewTester(func() {
		Render(Props{
			Libraries:      func() []models.CorpusLibrary { return nil },
			Selected:       func() int { return 0 },
			NewLibraryName: &newName,
			OnCreateLibrary: func(name string) {
				created = true
				newName = name
			},
		})
	}, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"语料收集库", "还没有语料库", "新建一个，收集可复用的原句。", "新建语料库"} {
		if !tt.HasText(want) {
			t.Fatalf("empty corpus page is missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("原句逐字保留，只作为可选表达参考。") {
		t.Fatalf("empty corpus page rendered the entries card: %q", tt.Texts())
	}
	if err := tt.Click("新建语料库"); err != nil {
		t.Fatalf("click new library: %v", err)
	}
	if !created {
		t.Fatal("new library did not call the creator")
	}
	assertReactiveClean(t, tt)
}

func TestPreviewTruncatesSingleAndMultiLine(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		limit int
		want  string
	}{
		{"empty", "", 4, ""},
		{"single fits", "雨夜", 4, "雨夜"},
		{"single clips", "雨夜石阶", 2, "雨夜…"},
		{"single zero", "雨夜", 0, "…"},
		{"lines joined", " 第一行 \n\n 第二行 ", 12, "第一行；第二行"},
		{"lines clip exact", "第一行\n第二行", 3, "第一行…"},
		{"lines clip separator", "第一行\n第二行", 4, "第一行；…"},
		{"lines clip part", "第一行\n第二行", 6, "第一行；第二…"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := textutil.Preview(tc.text, tc.limit); got != tc.want {
				t.Fatalf("preview(%q, %d) = %q, want %q", tc.text, tc.limit, got, tc.want)
			}
		})
	}
}
