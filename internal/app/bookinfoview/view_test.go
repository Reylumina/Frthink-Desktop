package bookinfoview

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"
)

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
	if err != nil {
		t.Fatalf("decode cover: %v", err)
	}
	if source == nil {
		t.Fatal("cover did not decode")
	}
	return source
}

func TestRenderShowsDraftsAndInvokesActions(t *testing.T) {
	title := "旧书名"
	synopsis := "旧简介"
	counts := map[string]int{}
	tt := ui.NewTester(func() {
		Render(Props{
			TitleDraft:    &title,
			SynopsisDraft: &synopsis,
			Cover:         coverSource(t),
			HasCover:      true,
			OnClose:       func() { counts["close"]++ },
			OnPickCover:   func() { counts["pick"]++ },
			OnRemoveCover: func() { counts["remove"]++ },
			OnSave:        func() { counts["save"]++ },
		})
	}, 640, 640)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"书项目信息", "书名与简介会显示在书架和工作台。", "书名", "简介", "封面", "选择图片…", "移除封面", "取消", "保存"} {
		if !tt.HasText(want) {
			t.Fatalf("book info dialog is missing %q: %q", want, tt.Texts())
		}
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "书名")
	if !ok || field.Value != title {
		t.Fatalf("title field = %+v, %v", field, ok)
	}
	foundSynopsis := false
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Value == synopsis && info.Bounds.W > 0 {
			foundSynopsis = true
		}
	}
	if !foundSynopsis {
		t.Fatalf("synopsis field with %q is missing: %+v", synopsis, tt.AccessAll())
	}

	for _, label := range []string{"选择图片…", "移除封面", "保存", "取消", "关闭"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tt.Frame()
	}
	want := map[string]int{"pick": 1, "remove": 1, "save": 1, "close": 2}
	for name, n := range want {
		if counts[name] != n {
			t.Fatalf("%s calls = %d, want %d (all: %v)", name, counts[name], n, counts)
		}
	}
}

func TestRenderHidesRemoveCoverWithoutPayload(t *testing.T) {
	called := false
	tt := ui.NewTester(func() {
		Render(Props{
			OnRemoveCover: func() { called = true },
		})
	}, 640, 640)
	t.Cleanup(tt.Close)
	tt.Frame()

	if tt.HasText("移除封面") {
		t.Fatalf("empty dialog showed the remove control: %q", tt.Texts())
	}
	if called {
		t.Fatal("remove cover ran without a click")
	}
}
