package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// A reply that is plain prose takes the left-aligned body renderer at the same
// size as the manuscript; anything with Markdown structure keeps that renderer.
func TestPlainProseDetection(t *testing.T) {
	prose := "海风从石缝里穿过。\n\n那石卵轻轻一颤，像是听了许久，终于应了一声。"
	if !isPlainProse(prose) {
		t.Fatal("plain prose was treated as Markdown")
	}
	for _, text := range []string{"# 标题", "- 一条", "* 一条", "> 引用", "**重**", "`code`", "1. 一条", "```\ncode\n```"} {
		if isPlainProse(text) {
			t.Fatalf("%q was treated as prose", text)
		}
	}
	paragraphs := splitProseParagraphs("一\n\n二\n\n三")
	if len(paragraphs) != 3 || paragraphs[1] != "二" {
		t.Fatalf("paragraphs = %q", paragraphs)
	}
}

// Thinking rests closed, then opens under its own disclosure at one size down
// with compact leading.
func TestThinkingStartsCollapsed(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	reasoning := "先确认这一段的节奏。\n\n只留仙石和风。"
	message := models.NewChatMessage(models.RoleAssistant, "海风从石缝里穿过。")
	message.SetReasoning(reasoning, 0)
	a.session.Payload.Messages = []models.ChatMessage{message}
	a.Invalidate()
	tt.Frame()
	label := "思考过程"
	if !tt.HasText(label) {
		t.Fatalf("thinking has no disclosure: %q", tt.Texts())
	}
	if tt.HasText("先确认这一段的节奏。") {
		t.Fatal("thinking shows while collapsed")
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("先确认这一段的节奏。") {
		t.Fatalf("the disclosure did not open: %q", tt.Texts())
	}
	if !a.writer.chatThinkingOpen[message.ID] {
		t.Fatal("the open state did not reach the app")
	}
	var thinkingY, answerY float32 = -1, -1
	for _, info := range tt.AccessAll() {
		switch info.Name {
		case "先确认这一段的节奏。":
			thinkingY = info.Bounds.Y
		case "海风从石缝里穿过。":
			answerY = info.Bounds.Y
		}
	}
	if thinkingY < 0 || answerY < 0 || thinkingY <= answerY {
		t.Fatalf("thinking (y=%.1f) should sit below answer (y=%.1f)", thinkingY, answerY)
	}
}

// Every turn carries its estimate under the bubble, so a long reply shows what
// it cost without opening the generation panel. The line belongs to the turn's
// hover state, like its actions: an idle transcript shows prose only.
func TestChatTurnsCarryTokenCounts(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.session.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "石猴出世这一段太快了，慢下来。"),
		models.NewChatMessage(models.RoleAssistant, "海风从石缝里穿过。"),
	}
	a.Invalidate()
	tt.Frame()
	countTokens := func() int {
		count := 0
		for _, text := range tt.Texts() {
			digits, ok := strings.CutSuffix(text, " token")
			if !ok || digits == "" {
				continue
			}
			if strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }) < 0 {
				count++
			}
		}
		return count
	}
	if got := countTokens(); got < 2 {
		t.Fatalf("resting turns show %d token lines, want one per role: %q", got, tt.Texts())
	}
	for _, turn := range []string{"石猴出世这一段太快了，慢下来。", "海风从石缝里穿过。"} {
		hoverText(t, tt, turn)
		if countTokens() < 1 {
			t.Fatalf("the turn %q shows no token count: %q", turn, tt.Texts())
		}
	}
}

// The switcher is the rail's only book identity. The chapter directory appears
// only on the reader route, while writer keeps the rail free of chapters.
func TestWriterRailUsesChapters(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	a.session.Project.Title = "夜航西飞"
	a.session.Body.Set("第一章 雨夜\n灯亮着。")
	a.session.Payload.Chapters = models.ScanChapters(a.session.Body.String())
	tt.Frame()

	if got := byRole(tt, ui.RoleButton, "夜航西飞"); len(got) != 0 {
		t.Fatalf("the shelf repeats the active book in %d rows", len(got))
	}
	if _, ok := tt.AccessByRole(ui.RoleMenuButton, bookSwitcherName); !ok {
		t.Fatal("the single book switcher is missing")
	}
	if got := byRole(tt, ui.RoleButton, "第一章 雨夜"); len(got) != 0 {
		t.Fatalf("writer rail should not show chapter rows, got %d", len(got))
	}
	a.router.Push("/read/" + a.session.Project.ID)
	tt.Frame()
	chapter := byRole(tt, ui.RoleButton, "第一章 雨夜")
	if len(chapter) != 1 {
		t.Fatalf("reader chapter rows = %d: %q", len(chapter), tt.Texts())
	}
	bounds := chapter[0].Bounds
	tt.ClickAt(ui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + bounds.H/2})
	tt.Frame()
	if want := "/read/" + a.session.Project.ID; a.router.Path() != want {
		t.Fatalf("chapter route = %q, want %q", a.router.Path(), want)
	}
}

// vertical group per vendor, and choosing a model switches both the provider
// and the model.
func TestModelPanelListsConfiguredProvidersOnly(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	hidden := models.NewProviderSetting(models.ProviderOpenAICompatible)
	hidden.Model = "hidden-model"
	a.settings.Providers = append(a.settings.Providers, hidden)
	active := a.settings.ActiveProvider()
	a.providerCtrl.apiKeys[active.ID] = "test-key"
	a.providerCtrl.chatModelOptions = map[string][]string{active.ID: {"model-a", "model-b"}}
	a.providerCtrl.chatModelBusy = map[string]bool{}
	a.providerCtrl.chatModelErr = map[string]string{}
	if err := tt.Click("模型与思考"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("model-a") || !tt.HasText("model-b") {
		t.Fatalf("model list = %q", tt.Texts())
	}
	if tt.HasText("hidden-model") {
		t.Fatal("a provider without a key reached the list")
	}
	if err := tt.Click("model-b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.ActiveProviderID != active.ID || active.Model != "model-b" {
		t.Fatalf("selection = %s / %s", a.settings.ActiveProviderID, active.Model)
	}
}

func TestThinkingRowSingleLevelDoesNotRenderBlankSlider(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	or := models.NewProviderSetting(models.ProviderOpenRouter)
	or.Model = "test/single-effort"
	a.settings.Providers = []models.ProviderSetting{or}
	a.settings.ActiveProviderID = or.ID
	a.providerCtrl.apiKeys[or.ID] = "test-key"
	a.providerCtrl.chatModelOptions = map[string][]string{or.ID: {"test/single-effort"}}
	a.providerCtrl.chatModelBusy = map[string]bool{}
	a.providerCtrl.chatModelErr = map[string]string{}
	a.providerCtrl.reasoningCaps = map[string]map[string]models.ReasoningCapability{
		or.ID: {
			"test/single-effort": {
				Mandatory: true,
				Supported: []models.ThinkingLevel{models.ThinkingMedium},
			},
		},
	}

	if err := tt.Click("模型与思考"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("思考") || !tt.HasText(models.ThinkingMedium.DisplayName()) {
		t.Fatalf("single-level thinking row missing label: %q", tt.Texts())
	}
	if got := byRole(tt, ui.RoleSlider, "思考"); len(got) != 0 {
		t.Fatalf("single-level thinking row should not render a blank slider, got %d", len(got))
	}
}

func TestUserMessageRowHasFocusableMenuButtonAtRest(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	a.session.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "先写一段雨夜。"),
	}
	a.Invalidate()
	tt.Frame()

	if _, ok := tt.AccessByRole(ui.RoleMenuButton, "消息操作"); !ok {
		t.Fatal("user message overflow menu button is not reachable in accessibility tree at rest")
	}
}

// TestUserBubbleLinesHaveLeadingAndParagraphGap verifies that single-newline
// lines inside a user bubble render with the expected line leading and explicit
// paragraph spacing rather than collapsing into a single dense block.
func TestUserBubbleLinesHaveLeadingAndParagraphGap(t *testing.T) {
	a := newTestApp(t)
	a.settings.BodyFontSize = 15
	a.settings.ReaderLineHeight = 1.5
	a.settings.ParagraphGap = 12
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	a.session.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "第一段指令。\n第二段指令。"),
	}
	a.Invalidate()
	settlePage(tt)

	var p1, p2 ui.Rect
	for _, info := range tt.AccessAll() {
		if info.Role != ui.RoleText {
			continue
		}
		switch info.Name {
		case "第一段指令。":
			p1 = info.Bounds
		case "第二段指令。":
			p2 = info.Bounds
		}
	}
	if p1.H <= 0 || p2.H <= 0 {
		t.Fatalf("bubble paragraphs missing: p1=%+v p2=%+v texts=%q", p1, p2, tt.Texts())
	}
	if p1.H < 20 {
		t.Fatalf("bubble line height %.1f is too tight for 15 pt * 1.5 leading", p1.H)
	}
	gap := p2.Y - (p1.Y + p1.H)
	if gap < 10 || gap > 14 {
		t.Fatalf("bubble paragraph gap = %.1f, want ~12 DIP", gap)
	}
}

// TestWriterTranscriptAndComposerAlignOnCenterline verifies that the transcript
// prose column and the composer input text share the exact left edge regardless
// of whether the anchor rail has enough turns to render dots.
func TestWriterTranscriptAndComposerAlignOnCenterline(t *testing.T) {
	for _, turns := range []int{1, 3} {
		a := newTestApp(t)
		tt := ui.NewTester(a.View, 1280, 820)
		newBook(t, tt)
		for i := range turns {
			a.session.Payload.Messages = append(a.session.Payload.Messages,
				models.NewChatMessage(models.RoleUser, fmt.Sprintf("指令 %d", i+1)),
				models.NewChatMessage(models.RoleAssistant, fmt.Sprintf("回复 %d", i+1)),
			)
		}
		a.Invalidate()
		settlePage(tt)

		var replyX, modelPillX float32 = -1, -1
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleButton && info.Name == "展开回复" && replyX < 0 {
				replyX = info.Bounds.X
			}
			if info.Role == ui.RoleButton && info.Name == "模型与思考" {
				modelPillX = info.Bounds.X
			}
		}
		if replyX < 0 || modelPillX < 0 {
			t.Fatalf("turns=%d: missing replyX=%.1f or modelPillX=%.1f", turns, replyX, modelPillX)
		}
		if diff := replyX - modelPillX; diff < -3 || diff > 3 {
			t.Fatalf("turns=%d: transcript left (%.1f) and composer left (%.1f) differ by %.1f DIP",
				turns, replyX, modelPillX, diff)
		}
	}
}
