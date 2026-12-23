package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

func TestStreamingReplyUpdatesWithoutMainContentRemake(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	newBook(t, tt)
	settlePage(tt)

	mainContent := map[string]bool{}
	from := len(tt.Remakes())
	a.Invalidate()
	tt.Frame()
	for _, r := range remakesSince(tt, from) {
		mainContent[r.At] = true
	}
	if len(mainContent) == 0 {
		t.Fatal("invalidation did not remake main content")
	}
	settlePage(tt)
	assertReactiveClean(t, tt)

	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, "")
	s.Payload.Messages = []models.ChatMessage{reply}
	s.Streaming = true
	s.StreamingMessageID = reply.ID
	s.appendContent(reply.ID, "第一句。")
	a.Invalidate()
	tt.Frame()
	settlePage(tt)
	if !tt.HasText("第一句。") {
		t.Fatalf("initial streaming reply is missing: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	s.appendContent(reply.ID, "第二句。")
	s.bumpStreamRev(a)
	tt.Frame()
	for _, r := range remakesSince(tt, from) {
		if mainContent[r.At] {
			t.Fatalf("streaming revision remade main content at %s", r.At)
		}
	}
	if !tt.HasText("第一句。第二句。") {
		t.Fatalf("streaming reply did not update: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestPopoversDoNotRebuildMainContent(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	newBook(t, tt)
	settlePage(tt)

	protected := map[string]bool{}
	recordProtected := func(name string, trigger func()) {
		t.Helper()
		from := len(tt.Remakes())
		trigger()
		tt.Frame()
		remakes := remakesSince(tt, from)
		if len(remakes) == 0 {
			t.Fatalf("%s invalidation remade no regions", name)
		}
		for _, r := range remakes {
			protected[r.At] = true
		}
	}
	recordProtected("sidebar", a.invalidateSidebar)
	recordProtected("main content", a.Invalidate)
	assertReactiveClean(t, tt)

	click := func(label string) func() {
		return func() {
			if err := tt.Click(label); err != nil {
				t.Fatalf("click %q: %v; texts = %q", label, err, tt.Texts())
			}
		}
	}
	escape := func() {
		tt.Key(0, ui.KeyEscape)
	}
	check := func(name, trigger, content string, dismiss func()) {
		t.Helper()
		from := len(tt.Remakes())
		click(trigger)()
		tt.Frame()
		if !tt.HasText(content) {
			t.Fatalf("%s did not show %q: %q", name, content, tt.Texts())
		}
		for _, r := range remakesSince(tt, from) {
			if protected[r.At] {
				t.Fatalf("opening %s remade shell/main content at %s", name, r.At)
			}
		}
		assertReactiveClean(t, tt)

		from = len(tt.Remakes())
		dismiss()
		tt.Frame()
		if tt.HasText(content) {
			t.Fatalf("%s stayed open after closing: %q", name, tt.Texts())
		}
		for _, r := range remakesSince(tt, from) {
			if protected[r.At] {
				t.Fatalf("closing %s remade shell/main content at %s", name, r.At)
			}
		}
		assertReactiveClean(t, tt)
	}

	check("model menu", "模型与思考", "模型与参数", click("收起"))
	check("body range", "范围", "发送范围", escape)
	check("writer materials", "资料", "写作资料", click("资料"))
	check("writer more", "更多", "清空聊天记录", click("更多"))

	s := a.session
	s.Editor.Set("hello world")
	s.EditorState.SetSelections(editor.Selection{Anchor: 0, Head: 5})
	a.Invalidate()
	tt.Frame()
	check("rewrite", "改写", "改写选中正文", click("收起"))

	a.pushPage("/read/" + s.Project.ID)
	settlePage(tt)
	recordProtected("sidebar", a.invalidateSidebar)
	recordProtected("main content", a.Invalidate)
	assertReactiveClean(t, tt)

	check("reader display", "阅读显示", "护眼深色纸张", click("阅读显示"))
	check("reader more", "更多阅读操作", "在此处加书签", escape)
}

func TestProviderActionsUpdateWithoutRemakingSettingsShell(t *testing.T) {
	a := newTestApp(t)
	a.settings.Providers = []models.ProviderSetting{
		models.NewProviderSetting(models.ProviderDeepSeek),
		models.NewProviderSetting(models.ProviderAnthropic),
	}
	a.settings.ActiveProviderID = a.settings.Providers[0].ID
	a.settingsProvider = 0
	a.router.Replace("/settings")

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)

	countText := func(want string) int {
		n := 0
		for _, text := range tt.Texts() {
			if text == want {
				n++
			}
		}
		return n
	}

	// The rail summary, the provider strip tab and the editor card title all
	// name the active provider.
	if !tt.HasText("接口协议") || !tt.HasExactText("当前") || tt.HasText("设为当前") {
		t.Fatalf("initial provider editor is incomplete: %q", tt.Texts())
	}
	if got := countText("DeepSeek"); got != 3 {
		t.Fatalf("initial DeepSeek mentions = %d, want 3: %q", got, tt.Texts())
	}
	assertReactiveClean(t, tt)

	assertSettingsScoped := func(what string, remakes []ui.Remake) {
		t.Helper()
		if len(remakes) == 0 {
			t.Fatalf("%s remade no provider regions", what)
		}
		for _, r := range remakes {
			if !strings.Contains(r.At, "settings.go:") {
				t.Fatalf("%s remade the shell or an unrelated region at %s", what, r.At)
			}
		}
	}

	// Switching the editor to Claude refreshes the strip, editor and rail
	// summary without touching the rest of the settings page.
	from := len(tt.Remakes())
	if err := tt.Click("Claude"); err != nil {
		t.Fatalf("click Claude provider tab: %v; texts = %q", err, tt.Texts())
	}
	tt.Frame()
	if a.settingsProvider != 1 {
		t.Fatalf("settingsProvider = %d, want 1", a.settingsProvider)
	}
	if tt.HasText("接口协议") || !tt.HasText("设为当前") || tt.HasExactText("当前") {
		t.Fatalf("editor did not switch to Claude: %q", tt.Texts())
	}
	if got := countText("DeepSeek"); got != 2 {
		t.Fatalf("DeepSeek mentions after switching tab = %d, want 2 (strip tab and rail detail): %q", got, tt.Texts())
	}
	if got := countText("Claude"); got != 2 {
		t.Fatalf("Claude mentions after switching tab = %d, want 2 (strip tab and editor title): %q", got, tt.Texts())
	}
	assertSettingsScoped("switching provider tab", remakesSince(tt, from))
	assertReactiveClean(t, tt)

	// Activating Claude updates the badge, the editor actions, the rail
	// summary and the footer status in place.
	from = len(tt.Remakes())
	if err := tt.Click("设为当前"); err != nil {
		t.Fatalf("click 设为当前: %v; texts = %q", err, tt.Texts())
	}
	tt.Frame()
	if a.settings.ActiveProviderID != a.settings.Providers[1].ID {
		t.Fatalf("active provider = %q, want %q", a.settings.ActiveProviderID, a.settings.Providers[1].ID)
	}
	if tt.HasText("设为当前") || !tt.HasExactText("当前") {
		t.Fatalf("active badge did not follow activation: %q", tt.Texts())
	}
	if got := countText("DeepSeek"); got != 1 {
		t.Fatalf("DeepSeek mentions after activating = %d, want 1 (strip tab only): %q", got, tt.Texts())
	}
	if got := countText("Claude"); got != 3 {
		t.Fatalf("Claude mentions after activating = %d, want 3 (strip tab, editor title and rail detail): %q", got, tt.Texts())
	}
	if !tt.HasText("当前AI服务商已切换") {
		t.Fatalf("footer status did not update: %q", tt.Texts())
	}
	assertSettingsScoped("activating provider", remakesSince(tt, from))
	assertReactiveClean(t, tt)
}

func TestOverflowMenuDoesNotRebuildShell(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("菜单的书")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一句"),
		models.NewChatMessage(models.RoleAssistant, "雨停了，铁皮屋顶开始反光。"),
	}
	a.router.Replace("/write/" + s.Project.ID)

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	protected := map[string]bool{}
	recordProtected := func(name string, trigger func()) {
		t.Helper()
		from := len(tt.Remakes())
		trigger()
		tt.Frame()
		remakes := remakesSince(tt, from)
		if len(remakes) == 0 {
			t.Fatalf("%s invalidation remade no regions", name)
		}
		for _, r := range remakes {
			protected[r.At] = true
		}
	}
	recordProtected("sidebar", a.invalidateSidebar)
	recordProtected("main content", a.Invalidate)
	assertReactiveClean(t, tt)

	hoverText(t, tt, "雨停了，铁皮屋顶开始反光。")
	tt.Frame()
	assertReactiveClean(t, tt)

	replyKey := replyMenuKey(s.Payload.Messages[1].ID)
	from := len(tt.Remakes())
	clickRowMenu(t, tt, "回复操作", 1)
	tt.Frame()
	if !tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu did not open: %v", tt.Texts())
	}
	if got := a.overflowMenuKey.Peek(); got != replyKey {
		t.Fatalf("overflowMenuKey = %q, want %q", got, replyKey)
	}
	for _, r := range remakesSince(tt, from) {
		if protected[r.At] {
			t.Fatalf("opening the overflow menu remade shell/main content at %s", r.At)
		}
	}
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu stayed open after Escape: %v", tt.Texts())
	}
	if got := a.overflowMenuKey.Peek(); got != "" {
		t.Fatalf("overflowMenuKey = %q after closing, want empty", got)
	}
	for _, r := range remakesSince(tt, from) {
		if protected[r.At] {
			t.Fatalf("closing the overflow menu remade shell/main content at %s", r.At)
		}
	}
	assertReactiveClean(t, tt)
}

func TestReplyAndThinkingTogglesUpdateLocallyWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("局部折叠")
	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, strings.Repeat("雨落在铁皮屋顶上。", 10)+"\n\n隐藏正文_UNIQUE_BODY。")
	reply.SetReasoning("先确认这一段的节奏。\n\n只留仙石和风。", 0)
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "继续写"),
		reply,
	}
	a.router.Replace("/write/" + s.Project.ID)

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)
	if builds != 1 {
		t.Fatalf("initial mount built the view %d times", builds)
	}
	countMarker := func() int {
		n := 0
		for _, text := range tt.Texts() {
			if strings.Contains(text, "UNIQUE_BODY") {
				n++
			}
		}
		return n
	}
	revBefore := a.rev.Peek()

	if countMarker() != 1 || !tt.HasText("展开回复") {
		t.Fatalf("collapsed reply state = %q", tt.Texts())
	}
	if err := tt.Click("展开回复"); err != nil {
		t.Fatalf("click 展开回复: %v", err)
	}
	tt.Frame()
	if !a.chatReplyOpen[reply.ID] || !tt.HasText("收起回复") || countMarker() < 2 {
		t.Fatalf("expanded reply = map %v, texts %q", a.chatReplyOpen, tt.Texts())
	}
	if a.rev.Peek() != revBefore || builds != 1 {
		t.Fatalf("expanding a reply rebuilt the page (rev %d -> %d, builds %d)", revBefore, a.rev.Peek(), builds)
	}
	if err := tt.Click("收起回复"); err != nil {
		t.Fatalf("click 收起回复: %v", err)
	}
	tt.Frame()
	if a.chatReplyOpen[reply.ID] || !tt.HasText("展开回复") || countMarker() != 1 {
		t.Fatalf("recollapsed reply = map %v, texts %q", a.chatReplyOpen, tt.Texts())
	}
	if a.rev.Peek() != revBefore || builds != 1 {
		t.Fatalf("collapsing a reply rebuilt the page (rev %d -> %d, builds %d)", revBefore, a.rev.Peek(), builds)
	}

	if tt.HasText("先确认这一段的节奏。") {
		t.Fatalf("reasoning shows while collapsed: %q", tt.Texts())
	}
	if err := tt.Click("思考过程"); err != nil {
		t.Fatalf("click 思考过程: %v", err)
	}
	tt.Frame()
	if !a.chatThinkingOpen[reply.ID] || !tt.HasText("先确认这一段的节奏。") {
		t.Fatalf("opened thinking = map %v, texts %q", a.chatThinkingOpen, tt.Texts())
	}
	if a.rev.Peek() != revBefore || builds != 1 {
		t.Fatalf("opening thinking rebuilt the page (rev %d -> %d, builds %d)", revBefore, a.rev.Peek(), builds)
	}
	if err := tt.Click("思考过程"); err != nil {
		t.Fatalf("click 思考过程 to close: %v", err)
	}
	tt.Frame()
	if a.chatThinkingOpen[reply.ID] || tt.HasText("先确认这一段的节奏。") {
		t.Fatalf("closed thinking = map %v, texts %q", a.chatThinkingOpen, tt.Texts())
	}
	if a.rev.Peek() != revBefore || builds != 1 {
		t.Fatalf("closing thinking rebuilt the page (rev %d -> %d, builds %d)", revBefore, a.rev.Peek(), builds)
	}
	assertReactiveClean(t, tt)
}

func TestStreamingSplitsContentAndReasoningRevisionsWithIncrementalTokens(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("流式增量")
	a.agentMode = true
	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, "")
	s.Payload.Messages = []models.ChatMessage{reply}
	s.Streaming = true
	s.StreamingMessageID = reply.ID
	s.AgentTask = models.AgentTaskUI{Visible: true, Status: "running", Phase: "准备上下文"}

	streamBefore := s.streamSignal().Peek()
	reasonBefore := s.reasoningStreamSignal().Peek()

	first := streamDeltaBatch{}
	first.add(streamDeltaContent, "第一段")
	first.apply(s, a, reply.ID)

	if s.streamSignal().Peek() <= streamBefore {
		t.Fatalf("content delta left streamRev at %d", s.streamSignal().Peek())
	}
	if s.reasoningStreamSignal().Peek() != reasonBefore {
		t.Fatalf("content delta bumped reasoningStreamRev %d -> %d", reasonBefore, s.reasoningStreamSignal().Peek())
	}
	if s.AgentTask.Phase != "正文撰写" {
		t.Fatalf("content phase = %q, want 正文撰写", s.AgentTask.Phase)
	}
	if s.generation.VisibleChunks != 1 || s.generation.ReasoningChunks != 0 {
		t.Fatalf("content chunks = %d/%d, want 1/0", s.generation.VisibleChunks, s.generation.ReasoningChunks)
	}
	if s.generation.CompletionTokens <= 0 || s.generation.FirstToken.IsZero() {
		t.Fatalf("generation stats did not note the content delta: %+v", s.generation)
	}

	msg := &s.Payload.Messages[0]
	bodyOnly := bufferedMessageTokens(s, msg, true)
	if bodyOnly.bodyTokens != llm.Estimate("第一段") || bodyOnly.bodyTokens <= 0 {
		t.Fatalf("streaming body tokens = %d, want %d", bodyOnly.bodyTokens, llm.Estimate("第一段"))
	}
	afterContentStream := s.streamSignal().Peek()
	afterContentReason := s.reasoningStreamSignal().Peek()

	second := streamDeltaBatch{}
	second.add(streamDeltaReasoning, "思考")
	second.apply(s, a, reply.ID)

	if s.reasoningStreamSignal().Peek() <= afterContentReason {
		t.Fatalf("reasoning delta left reasoningStreamRev at %d", s.reasoningStreamSignal().Peek())
	}
	if s.streamSignal().Peek() != afterContentStream {
		t.Fatalf("reasoning delta bumped streamRev %d -> %d", afterContentStream, s.streamSignal().Peek())
	}
	if s.AgentTask.Phase != "思考推演" {
		t.Fatalf("reasoning phase = %q, want 思考推演", s.AgentTask.Phase)
	}
	if s.generation.ReasoningChunks != 1 {
		t.Fatalf("reasoning chunks = %d, want 1", s.generation.ReasoningChunks)
	}

	withReasoning := bufferedMessageTokens(s, msg, true)
	if withReasoning.reasoningTokens != llm.Estimate("思考") || withReasoning.tokens <= bodyOnly.tokens {
		t.Fatalf("streaming tokens after reasoning = %+v, before = %+v", withReasoning, bodyOnly)
	}
	afterReasonStream := s.streamSignal().Peek()
	afterReasonReason := s.reasoningStreamSignal().Peek()

	third := streamDeltaBatch{}
	third.add(streamDeltaContent, "正文")
	third.apply(s, a, reply.ID)

	if s.streamSignal().Peek() <= afterReasonStream {
		t.Fatalf("second content delta left streamRev at %d", s.streamSignal().Peek())
	}
	if s.reasoningStreamSignal().Peek() != afterReasonReason {
		t.Fatalf("second content delta bumped reasoningStreamRev %d -> %d", afterReasonReason, s.reasoningStreamSignal().Peek())
	}

	grown := bufferedMessageTokens(s, msg, true)
	wantBody := llm.Estimate("第一段") + llm.Estimate("正文")
	if grown.bodyTokens != wantBody || grown.tokens <= withReasoning.tokens {
		t.Fatalf("incremental body tokens = %d, want %d (total %d, previous %d)", grown.bodyTokens, wantBody, grown.tokens, withReasoning.tokens)
	}
	if grown.bodyTokens == llm.Estimate("第一段正文") {
		t.Fatalf("streaming token path rescanned the accumulated body (got full estimate %d)", grown.bodyTokens)
	}

	s.flushStreamBuffers()
	if got := s.Payload.Messages[0].Content(); got != "第一段正文" {
		t.Fatalf("streamed content = %q", got)
	}
	if got := s.Payload.Messages[0].Reasoning(); got != "思考" {
		t.Fatalf("streamed reasoning = %q", got)
	}

	s.Streaming = false
	s.StreamingMessageID = ""
	s.dropStreamBuffers()
	if s.streamEstMsgID != "" || s.streamEstBodyTokens != 0 || s.streamEstReasonTokens != 0 {
		t.Fatalf("estimate state survived stream end: id=%q body=%d reasoning=%d",
			s.streamEstMsgID, s.streamEstBodyTokens, s.streamEstReasonTokens)
	}
	exact := bufferedMessageTokens(s, &s.Payload.Messages[0], false)
	if exact.bodyTokens != llm.Estimate("第一段正文") || exact.reasoningTokens != llm.Estimate("思考") {
		t.Fatalf("exact tokens after streaming = %+v", exact)
	}
}
