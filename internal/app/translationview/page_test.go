package translationview

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"frthink/internal/core/models"
	"frthink/internal/design"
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

func sourceEditor(text string) *richtext.Document {
	return richtext.NewDocument(richtext.NewText(text))
}

func baseProps() Props {
	return Props{
		ProviderLabel:    "测试服务商 · test-model",
		PageWidth:        1064,
		Source:           sourceEditor(""),
		SourceTheme:      richtext.DefaultTheme(),
		MenuKey:          ui.NewSignal(""),
		ReaderFont:       design.FontFamily,
		ReaderFontSize:   float32(design.TypeBodySize),
		ReaderLineHeight: design.TypeBodyLine,
	}
}

func TestEmptyState(t *testing.T) {
	props := baseProps()
	var read, back, importSource, segment int
	props.OnRead = func() { read++ }
	props.OnBack = func() { back++ }
	props.OnImport = func() { importSource++ }
	props.OnSegment = func() { segment++ }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"翻译工作台",
		"测试服务商 · test-model",
		"阅读",
		"返回创作",
		"原文",
		"导入文件",
		"翻译全部",
		"分段",
		"重译全部",
		"分段对照",
		"0 段",
		"还没有分段",
		"在左侧粘贴或导入原文，点击「分段」开始翻译。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("empty state is missing %q: %q", want, tt.Texts())
		}
	}
	if info, ok := tt.AccessByRole(ui.RoleButton, "重译全部"); !ok || !info.Disabled {
		t.Fatalf("empty state 重译全部 = %+v, %v; want disabled", info, ok)
	}
	if info, ok := tt.AccessByRole(ui.RoleButton, "翻译全部"); !ok || !info.Disabled {
		t.Fatalf("empty state 翻译全部 = %+v, %v; want disabled", info, ok)
	}

	clicks := []struct {
		label string
		count *int
	}{
		{"阅读", &read},
		{"返回创作", &back},
		{"导入文件", &importSource},
		{"分段", &segment},
	}
	for _, click := range clicks {
		if err := tt.Click(click.label); err != nil {
			t.Fatalf("click %s: %v", click.label, err)
		}
		tt.Frame()
		if *click.count != 1 {
			t.Fatalf("%s callback calls = %d, want 1", click.label, *click.count)
		}
	}
	assertReactiveClean(t, tt)
}

func TestSegmentsAndActions(t *testing.T) {
	props := baseProps()
	props.Source = sourceEditor("第一段原文。第二段原文。")
	props.Plan = []models.PlannedTranslation{
		{Index: 0, Text: "第一段原文。", Hash: "hash-a"},
		{Index: 1, Text: "第二段原文。", Hash: "hash-b"},
	}
	props.TranslationCache = map[string]string{
		"hash-a": "第一段译文。",
		"hash-b": " \n\t ",
	}
	props.Done = 1
	props.Total = 2
	props.Stale = true
	props.SourceLoadFailed = true
	props.TranslationFailed = true
	props.TranslationError = "请求超时"

	var translateAll, segment, retranslateAll int
	var retranslated []int
	var copied string
	props.OnTranslateAll = func() { translateAll++ }
	props.OnSegment = func() { segment++ }
	props.OnRetranslateAll = func() { retranslateAll++ }
	props.OnRetranslateSegment = func(index int) { retranslated = append(retranslated, index) }
	props.OnCopyTranslation = func(text string) { copied = text }

	tt := ui.NewTester(func() { Render(props) }, 1400, 1000)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"分段对照",
		"2 段",
		"第 1 段",
		"已翻译",
		"第一段原文。",
		"第一段译文。",
		"第 2 段",
		"待翻译",
		"第二段原文。",
		"进度 1/2 段",
		"50%",
		"原文已修改，点击「分段」刷新列表。",
		"原文文件无法读取",
		"已停止写回，修复 source.txt 后重新打开。",
		"译文读取失败",
		"已停止写回，修复 translations.json 后重新打开。",
		"翻译失败",
		"请求超时",
	} {
		if !tt.HasText(want) {
			t.Fatalf("segment view is missing %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasExactText("\u3000\u3000第一段译文。") {
		t.Fatalf("translated prose was not indented: %q", tt.Texts())
	}

	for _, button := range []string{"翻译全部", "分段", "重译全部"} {
		if err := tt.Click(button); err != nil {
			t.Fatalf("click %s: %v", button, err)
		}
		tt.Frame()
	}
	if translateAll != 1 || segment != 1 || retranslateAll != 1 {
		t.Fatalf("action callbacks = translate %d, segment %d, retranslate %d; want 1 each",
			translateAll, segment, retranslateAll)
	}

	if err := tt.Click("更多操作"); err != nil {
		t.Fatalf("open segment menu: %v", err)
	}
	tt.Frame()
	if !tt.HasText("重译这一段") || !tt.HasText("复制译文") {
		t.Fatalf("segment menu is missing actions: %q", tt.Texts())
	}
	if err := tt.Click("复制译文"); err != nil {
		t.Fatalf("copy translation: %v", err)
	}
	tt.Frame()
	if copied != "第一段译文。" {
		t.Fatalf("copied translation = %q, want raw prose", copied)
	}
	if got := props.MenuKey.Peek(); got != "" {
		t.Fatalf("menu key after copy = %q, want empty", got)
	}

	if err := tt.Click("更多操作"); err != nil {
		t.Fatalf("reopen segment menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("重译这一段"); err != nil {
		t.Fatalf("retranslate segment: %v", err)
	}
	tt.Frame()
	if len(retranslated) != 1 || retranslated[0] != 0 {
		t.Fatalf("retranslated segment indexes = %v, want [0]", retranslated)
	}
	assertReactiveClean(t, tt)
}

func TestRunningState(t *testing.T) {
	props := baseProps()
	props.Source = sourceEditor("正在翻译的原文。")
	props.Plan = []models.PlannedTranslation{{Index: 0, Text: "正在翻译的原文。", Hash: "hash-a"}}
	props.Done = 0
	props.Total = 1
	props.Running = true

	var stopped int
	props.OnStop = func() { stopped++ }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, button := range []string{"导入文件", "翻译全部", "分段"} {
		if info, ok := tt.AccessByRole(ui.RoleButton, button); !ok || !info.Disabled {
			t.Fatalf("running state %s = %+v, %v; want disabled", button, info, ok)
		}
	}
	if !tt.HasText("停止") || tt.HasText("重译全部") {
		t.Fatalf("running controls = %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleProgress, "正在翻译"); !ok {
		t.Fatalf("running spinner missing: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleProgress, "进度 0/1 段"); !ok {
		t.Fatalf("progress readout missing: %q", tt.Texts())
	}
	if err := tt.Click("停止"); err != nil {
		t.Fatalf("stop translation: %v", err)
	}
	tt.Frame()
	if stopped != 1 {
		t.Fatalf("OnStop calls = %d, want 1", stopped)
	}

	if err := tt.Click("更多操作"); err != nil {
		t.Fatalf("open running segment menu: %v", err)
	}
	tt.Frame()
	if info, ok := tt.AccessByRole(ui.RoleMenuItem, "重译这一段"); !ok || !info.Disabled {
		t.Fatalf("running segment action = %+v, %v; want disabled", info, ok)
	}
	if tt.HasText("复制译文") {
		t.Fatalf("untranslated segment offered copy: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestInlineSegmentEdit(t *testing.T) {
	props := baseProps()
	props.Source = sourceEditor("第一段原文。")
	props.Plan = []models.PlannedTranslation{
		{Index: 0, Text: "第一段原文。", Hash: "hash-a"},
	}
	props.TranslationCache = map[string]string{
		"hash-a": "旧译文。",
	}
	props.Done = 1
	props.Total = 1

	editedIdx := -1
	var editedText string
	props.OnEditSegment = func(index int, newText string) {
		editedIdx = index
		editedText = newText
	}

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("编辑译文") {
		t.Fatalf("missing 编辑译文 action: %q", tt.Texts())
	}
	if err := tt.Click("编辑译文"); err != nil {
		t.Fatalf("click 编辑译文: %v", err)
	}
	tt.Frame()
	if !tt.HasText("保存修改") || !tt.HasText("取消") {
		t.Fatalf("inline editor controls missing: %q", tt.Texts())
	}

	// Cancel closes editor without firing callback.
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click 取消: %v", err)
	}
	tt.Frame()
	if editedIdx != -1 {
		t.Fatalf("cancel should not call OnEditSegment, got index %d", editedIdx)
	}
	if tt.HasText("保存修改") {
		t.Fatalf("editor stayed open after cancel: %q", tt.Texts())
	}

	// Reopen, edit draft, and save.
	if err := tt.Click("编辑译文"); err != nil {
		t.Fatalf("reopen 编辑译文: %v", err)
	}
	tt.Frame()
	if info, ok := tt.AccessByRole(ui.RoleTextField, "编辑译文内容"); ok {
		tt.ClickAt(info.Bounds.Center())
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Frame()
		tt.Type("新译文。")
		tt.Frame()
	} else {
		t.Fatalf("inline editor textarea missing: %+v", tt.AccessAll())
	}
	if err := tt.Click("保存修改"); err != nil {
		t.Fatalf("click 保存修改: %v", err)
	}
	tt.Frame()
	if editedIdx != 0 || editedText != "新译文。" {
		t.Fatalf("OnEditSegment got (%d, %q), want (0, %q)", editedIdx, editedText, "新译文。")
	}
	if tt.HasText("保存修改") {
		t.Fatalf("editor stayed open after save: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}
