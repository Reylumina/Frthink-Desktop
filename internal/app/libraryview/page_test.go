package libraryview

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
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

func testProjects() []models.Project {
	updated := time.Date(2026, 12, 23, 9, 30, 0, 0, time.UTC)
	firstCount, secondCount := 1200, 800
	return []models.Project{
		{
			ID: "book-a", Title: "雾港", Synopsis: "海雾漫过防波堤，旧灯塔仍在闪光。",
			BodyCharacterCount: &firstCount, UpdatedAt: models.Date{Time: updated},
		},
		{
			ID: "book-b", Title: "夜航",
			BodyCharacterCount: &secondCount, UpdatedAt: models.Date{Time: updated.Add(-time.Hour)},
		},
	}
}

func clickCard(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, title)
	if !ok {
		t.Fatalf("the card %q is not rendered: %q", title, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	tt.Frame()
}

func rightClickCard(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, title)
	if !ok {
		t.Fatalf("the card %q is not rendered: %q", title, tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	tt.Frame()
}

func TestRenderHeroGridAndActions(t *testing.T) {
	projects := testProjects()
	counts := map[string]int{}
	var read, opened models.Project
	tt := ui.NewTester(func() {
		Render(Props{
			UIFont:       design.FontFamily,
			ContentWidth: 1120,
			TrashCount:   1,
			Projects:     projects,
			Filtered:     func() []models.Project { return projects },
			OnRead:       func(project models.Project) { read = project },
			OnOpen:       func(project models.Project) { opened = project },
			OnNewProject: func() { counts["new"]++ },
			OnImport:     func() { counts["import"]++ },
			OnToggleTrash: func() {
				counts["trash"]++
			},
		})
	}, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"书架", "2 本书 · 2000 字 · 最近 12-23 09:30", "回收站 1", "导入存档", "新建书项目",
		"最近在写", "雾港", "海雾漫过防波堤，旧灯塔仍在闪光。", "夜航",
		"全部书目", "2 本", "继续写", "阅读",
	} {
		if !tt.HasText(want) {
			t.Fatalf("shelf is missing %q: %q", want, tt.Texts())
		}
	}

	if err := tt.Click("阅读"); err != nil {
		t.Fatalf("click hero read: %v", err)
	}
	if read.ID != "book-a" {
		t.Fatalf("hero read = %q, want book-a", read.ID)
	}
	clickCard(t, tt, "夜航")
	if opened.ID != "book-b" {
		t.Fatalf("card click opened %q, want book-b", opened.ID)
	}

	for _, label := range []string{"新建书项目", "导入存档", "回收站 1"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
	}
	if counts["new"] != 1 || counts["import"] != 1 || counts["trash"] != 1 {
		t.Fatalf("header actions = %v, want one call each", counts)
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

func TestSearchFiltersAndClears(t *testing.T) {
	projects := testProjects()
	projects = append(projects, models.Project{ID: "book-c", Title: "旧站台"})
	search := ui.NewSignal("")
	tt := ui.NewTester(func() {
		Render(Props{
			UIFont:       design.FontFamily,
			ContentWidth: 1120,
			Projects:     projects,
			Search:       search,
			Filtered: func() []models.Project {
				query := strings.ToLower(strings.TrimSpace(search.Peek()))
				if query == "" {
					return projects
				}
				out := make([]models.Project, 0, len(projects))
				for _, project := range projects {
					if strings.Contains(strings.ToLower(project.Title), query) {
						out = append(out, project)
					}
				}
				return out
			},
		})
	}, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, title := range []string{"雾港", "夜航", "旧站台"} {
		if !tt.HasText(title) {
			t.Fatalf("unfiltered shelf is missing %q", title)
		}
	}
	search.Set("雾")
	tt.Frame()
	if !tt.HasText("雾港") || tt.HasText("夜航") || tt.HasText("旧站台") {
		t.Fatalf("filtered shelf shows the wrong books: %q", tt.Texts())
	}
	if !tt.HasText("1 本") || !tt.HasText("清除") {
		t.Fatalf("filtered shelf is missing its count or clear action: %q", tt.Texts())
	}

	search.Set("不存在的书")
	tt.Frame()
	if !tt.HasText("没有匹配的书项目") {
		t.Fatalf("empty filter state is missing: %q", tt.Texts())
	}
	if err := tt.Click("清除"); err != nil {
		t.Fatalf("click clear: %v", err)
	}
	tt.Frame()
	if search.Peek() != "" {
		t.Fatalf("search after clear = %q, want empty", search.Peek())
	}
	for _, title := range []string{"雾港", "夜航", "旧站台"} {
		if !tt.HasText(title) {
			t.Fatalf("clearing search did not restore %q", title)
		}
	}
	assertReactiveClean(t, tt)
}

func TestEmptyStateAndTrashGrid(t *testing.T) {
	counts := map[string]int{}
	tt := ui.NewTester(func() {
		Render(Props{
			UIFont:       design.FontFamily,
			ContentWidth: 1120,
			OnNewProject: func() { counts["new"]++ },
			OnImport:     func() { counts["import"]++ },
			OnToggleTrash: func() {
				counts["trash"]++
			},
		})
	}, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()
	for _, want := range []string{"还没有书项目", "新建一本，或导入已有的书项目存档。", "回收站 0"} {
		if !tt.HasText(want) {
			t.Fatalf("empty shelf is missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("新建书项目"); err != nil {
		t.Fatalf("click empty new project: %v", err)
	}
	if counts["new"] != 1 {
		t.Fatalf("empty new project calls = %d, want 1", counts["new"])
	}
	if err := tt.Click("回收站 0"); err != nil {
		t.Fatalf("click trash toggle: %v", err)
	}
	if counts["trash"] != 1 {
		t.Fatalf("trash toggle calls = %d, want 1", counts["trash"])
	}

	trashedAt := models.Now()
	trashed := []models.Project{{
		ID: "book-trash", Title: "旧稿", BodyCharacterCount: new(1500),
		UpdatedAt: models.Now(), TrashedAt: &trashedAt,
	}}
	var restored, deleted models.Project
	back := 0
	trashTester := ui.NewTester(func() {
		Render(Props{
			UIFont:       design.FontFamily,
			ContentWidth: 1120,
			ShowTrash:    true,
			Projects:     trashed,
			Filtered:     func() []models.Project { return trashed },
			OnRestore:    func(project models.Project) { restored = project },
			OnDeleteForever: func(project models.Project) {
				deleted = project
			},
			OnToggleTrash: func() { back++ },
		})
	}, 1280, 900)
	t.Cleanup(trashTester.Close)
	trashTester.Frame()
	for _, want := range []string{"回收站", "返回书架", "旧稿", "1500 字", "恢复", "彻底删除"} {
		if !trashTester.HasText(want) {
			t.Fatalf("trash grid is missing %q: %q", want, trashTester.Texts())
		}
	}
	if err := trashTester.Click("恢复"); err != nil {
		t.Fatalf("click restore: %v", err)
	}
	if restored.ID != "book-trash" {
		t.Fatalf("restored = %q, want book-trash", restored.ID)
	}
	if err := trashTester.Click("彻底删除"); err != nil {
		t.Fatalf("click delete forever: %v", err)
	}
	if deleted.ID != "book-trash" {
		t.Fatalf("deleted = %q, want book-trash", deleted.ID)
	}
	if err := trashTester.Click("返回书架"); err != nil {
		t.Fatalf("click back to shelf: %v", err)
	}
	if back != 1 {
		t.Fatalf("back calls = %d, want 1", back)
	}
	assertReactiveClean(t, tt)
	assertReactiveClean(t, trashTester)
}

func TestGridVirtualizesRows(t *testing.T) {
	projects := make([]models.Project, 0, 30)
	for i := range 30 {
		projects = append(projects, models.Project{ID: fmt.Sprintf("book-%02d", i), Title: fmt.Sprintf("书 %02d", i)})
	}
	scroll := ui.NewScrollState()
	tt := ui.NewTester(func() {
		Render(Props{
			UIFont:       design.FontFamily,
			ContentWidth: 1120,
			Projects:     projects,
			ProjectsRev:  7,
			Scroll:       scroll,
			Filtered:     func() []models.Project { return projects },
			Columns:      func() int { return 3 },
		})
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("书 00") {
		t.Fatalf("first shelf row is missing: %q", tt.Texts())
	}
	if tt.HasText("书 29") {
		t.Fatalf("the shelf rendered a row far past the viewport: %q", tt.Texts())
	}

	point := ui.Point{X: 900, Y: 700}
	from := len(tt.Remakes())
	tt.Scroll(point, 0, 30)
	tt.Frame()
	if y := scroll.Y(); y <= 0 || y >= RowHeight {
		t.Fatalf("small scroll offset = %.1f, want within (0, %.1f)", y, RowHeight)
	}
	if len(tt.Remakes()) != from {
		t.Fatalf("a scroll inside one row window remade %d regions", len(tt.Remakes())-from)
	}

	tt.Scroll(point, 0, 5000)
	tt.Frame()
	if scroll.Y() <= RowHeight {
		t.Fatalf("large scroll offset = %.1f, want past one row", scroll.Y())
	}
	if !tt.HasText("书 29") {
		t.Fatalf("scrolling to the end did not render the last book: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestCardContextMenuActions(t *testing.T) {
	projects := testProjects()[:1]
	counts := map[string]int{}
	var branched, exported, trashed models.Project
	tt := ui.NewTester(func() {
		Render(Props{
			UIFont:       design.FontFamily,
			ContentWidth: 1120,
			Projects:     projects,
			Filtered:     func() []models.Project { return projects },
			OnBranches:   func(project models.Project) { branched = project },
			OnExportMarkdown: func(project models.Project) {
				exported = project
			},
			OnTrash: func(project models.Project) { trashed = project },
			OnReset: func(models.Project) { counts["reset"]++ },
		})
	}, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	rightClickCard(t, tt, "雾港")
	for _, want := range []string{"继续写", "阅读", "分支", "编辑信息", "导出", "重置本书…", "移到回收站"} {
		if !tt.HasText(want) {
			t.Fatalf("context menu is missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("分支"); err != nil {
		t.Fatalf("click branches: %v", err)
	}
	tt.Frame()
	if branched.ID != "book-a" {
		t.Fatalf("branched = %q, want book-a", branched.ID)
	}

	rightClickCard(t, tt, "雾港")
	if err := tt.Hover("导出"); err != nil {
		t.Fatalf("hover export submenu: %v", err)
	}
	if err := tt.Click("正文 Markdown"); err != nil {
		t.Fatalf("click markdown export: %v", err)
	}
	tt.Frame()
	if exported.ID != "book-a" {
		t.Fatalf("exported = %q, want book-a", exported.ID)
	}

	rightClickCard(t, tt, "雾港")
	if err := tt.Click("移到回收站"); err != nil {
		t.Fatalf("click trash item: %v", err)
	}
	tt.Frame()
	if trashed.ID != "book-a" {
		t.Fatalf("trashed = %q, want book-a", trashed.ID)
	}
	assertReactiveClean(t, tt)
}

func coverSource(t *testing.T) ui.ImageSource {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 120, 90, 200, 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	source, err := ui.DecodeBitmapScaled(buf.Bytes(), 256)
	if err != nil || source == nil {
		t.Fatalf("decode cover: %v", err)
	}
	return source
}

func TestBookCoverRendersImageAndPlaceholder(t *testing.T) {
	placeholder := models.Project{ID: "book-gradient", Title: "渐变封面"}
	imageProject := models.Project{ID: "book-image", Title: "图片封面"}
	source := coverSource(t)
	tt := ui.NewTester(func() {
		ui.Row().Style(style.Gap(design.Space3)).Children(func() {
			BookCover(placeholder, Cover{Hue: 120}, CoverWidth, CoverHeight)
			BookCover(imageProject, Cover{Source: source, Hue: 240}, CoverWidth, CoverHeight)
		})
	}, 520, 320)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("渐变封面") {
		t.Fatalf("the placeholder cover did not print its title: %q", tt.Texts())
	}
	if tt.HasText("图片封面") {
		t.Fatalf("the image cover printed its title over the artwork: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}
