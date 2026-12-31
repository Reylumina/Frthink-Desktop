package archive

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

func wrapTestEnvelope(t *testing.T, format string, plain []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	env := Envelope{
		Format:      format,
		Version:     EnvelopeVersion,
		Compression: CompressionName,
		CreatedAt:   models.Now().UnixMilli(),
		Payload:     base64.StdEncoding.EncodeToString(buf.Bytes()),
	}
	out, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sampleProject(t *testing.T) (models.Project, models.ProjectPayload, []models.UniverseEntry) {
	t.Helper()
	project := models.NewProject("测试书")
	project.Synopsis = "一句话简介"
	payload := models.NewProjectPayload()
	payload.Manuscript = "第一章\n正文。"
	payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一段"),
		models.NewChatMessage(models.RoleAssistant, "第一版"),
	}
	payload.Messages[1].AddVariant("第二版")
	payload.World.LongTermRules = "保持第一人称。"
	payload.World.SummarySourceMessageKeys = []string{"user:m1:abc"}
	payload.World.SummarySourceHash = (models.SummaryKey{}).SourceHash(payload.World.SummarySourceMessageKeys)
	payload.World.SummaryEnabled = true
	card := models.NewCharacterCard("林见")
	card.Identity = "守夜人"
	payload.World.Characters = []models.CharacterCard{card}
	payload.World.WorldbookEntries = []models.WorldbookEntry{{
		ID: "w1", Title: "某城", Body: "城墙很高", Enabled: true, UpdatedAt: models.Now(),
	}}
	payload.World.Events = []models.EventCard{models.NewEventCard("开场")}
	payload.World.StyleTemplate = "短句。"
	payload.BodyAppendReceipts = []models.BodyAppendReceipt{{
		ID: "r1", Location: 0, Text: "插入", CreatedAt: models.Now(),
	}}
	payload.RequestSnapshots = []models.RequestSnapshot{{
		ID: "s1", CreatedAt: models.Now(), ModelID: "test-model", SourceIDs: []string{"body:authoritative"},
		Messages: []models.LLMMessage{models.UserMessage("hi")},
	}}
	universe := []models.UniverseEntry{{
		ID: "u1", Title: "共享", Body: "共享设定", Kind: models.UniverseWorldbook, Enabled: true, UpdatedAt: models.Now(),
	}}
	payload.EnabledUniverseEntryIDs = []string{"u1"}
	return project, payload, universe
}

func TestExportWritesReadableJSON(t *testing.T) {
	project, payload, universe := sampleProject(t)
	data, err := ExportProjectJSON(project, payload, universe, "Hello.", []models.TranslationSegment{models.NewTranslationSegment("owner", project.ID, models.ContentHash("Hello."), 0, "你好。")}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := unwrapEnvelope(data)
	if err != nil {
		t.Fatal(err)
	}
	var doc Payload
	if err := json.Unmarshal(plain, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.FormatVersion != PayloadVersion || len(doc.Projects) != 1 {
		t.Fatalf("document = %+v", doc)
	}
	if !strings.Contains(string(plain), "authoritativeBody") {
		t.Fatalf("payload lost the body key: %s", plain)
	}
	if !strings.Contains(string(plain), `"content": "共享设定"`) {
		t.Fatalf("universe entry lost the Android content key: %s", plain)
	}
	if !strings.Contains(string(plain), `"index": 0`) || !strings.Contains(string(plain), `"text": "你好。"`) {
		t.Fatalf("translation lost the Android index/text keys: %s", plain)
	}
}

func TestRoundTrip(t *testing.T) {
	project, payload, universe := sampleProject(t)
	translation := models.NewTranslationSegment("owner", project.ID, models.ContentHash("Hello."), 0, "你好。")
	data, err := ExportProjectJSON(project, payload, universe, "Hello.", []models.TranslationSegment{translation}, json.RawMessage(`{"atNodeID":"n1"}`), json.RawMessage(`{"rootNodeID":"root"}`))
	if err != nil {
		t.Fatal(err)
	}
	backups, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Fatalf("backups = %d", len(backups))
	}
	got := backups[0]
	if got.Project.Title != "测试书" || got.Project.Synopsis != "一句话简介" {
		t.Fatalf("project = %+v", got.Project)
	}
	if got.Payload.Manuscript != payload.Manuscript {
		t.Fatalf("manuscript = %q", got.Payload.Manuscript)
	}
	if len(got.Payload.Messages) != 2 {
		t.Fatalf("messages = %d", len(got.Payload.Messages))
	}
	if got.Payload.Messages[1].SelectedVariant != 1 || got.Payload.Messages[1].Content() != "第二版" {
		t.Fatalf("assistant message = %+v", got.Payload.Messages[1])
	}
	if got.Payload.World.LongTermRules != "保持第一人称。" {
		t.Fatalf("rules = %q", got.Payload.World.LongTermRules)
	}
	if len(got.Payload.World.Characters) != 1 || got.Payload.World.Characters[0].Identity != "守夜人" {
		t.Fatalf("characters = %+v", got.Payload.World.Characters)
	}
	if len(got.Payload.World.WorldbookEntries) != 1 || got.Payload.World.WorldbookEntries[0].Body != "城墙很高" {
		t.Fatalf("worldbooks = %+v", got.Payload.World.WorldbookEntries)
	}
	if len(got.Payload.World.Events) != 1 || got.Payload.World.Events[0].Title != "开场" {
		t.Fatalf("events = %+v", got.Payload.World.Events)
	}
	if len(got.UniverseEntries) != 1 || got.UniverseEntries[0].Body != "共享设定" {
		t.Fatalf("universe = %+v", got.UniverseEntries)
	}
	if len(got.Payload.RequestSnapshots) != 1 || got.Payload.RequestSnapshots[0].ModelID != "test-model" {
		t.Fatalf("snapshots = %+v", got.Payload.RequestSnapshots)
	}
	if got.SourceText != "Hello." || len(got.Translations) != 1 || got.Translations[0].Payload != "你好。" {
		t.Fatalf("translation workspace = %q, %+v", got.SourceText, got.Translations)
	}
	if !strings.Contains(string(got.Narrative), `"atNodeID": "n1"`) {
		t.Fatalf("narrative = %s", got.Narrative)
	}
	if !strings.Contains(string(got.StoryGraph), `"rootNodeID": "root"`) {
		t.Fatalf("story graph = %s", got.StoryGraph)
	}
}

func TestParseRejectsBrokenJSON(t *testing.T) {
	if _, err := Parse([]byte("not an archive")); err == nil {
		t.Fatal("broken JSON was accepted")
	}
	if _, err := Parse([]byte(`{"formatVersion":9,"projects":[]}`)); err == nil {
		t.Fatal("a newer payload version was accepted")
	}
	if _, err := Parse([]byte(`{"formatVersion":-1,"projects":[]}`)); err == nil {
		t.Fatal("a negative payload version was accepted")
	}
}

func TestParseRejectsUnsupportedSnapshotSchemaVersion(t *testing.T) {
	data := []byte(`{"formatVersion":1,"projects":[{"projectId":"future","title":"未来版本","snapshot":{"schemaVersion":21}}]}`)
	if _, err := Parse(data); err == nil {
		t.Fatal("snapshot schemaVersion 21 was accepted")
	}
}

func TestFrthinkEnvelopeRoundTripAndErrors(t *testing.T) {
	project, payload, universe := sampleProject(t)
	translation := models.NewTranslationSegment("owner", project.ID, models.ContentHash("Hello."), 0, "你好。")
	exported, err := ExportProjectJSON(project, payload, universe, "Hello.", []models.TranslationSegment{translation}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := unwrapEnvelope(exported)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{ProjectFormat, ProjectsFormat} {
		envData := wrapTestEnvelope(t, format, plain)
		backups, err := Parse(envData)
		if err != nil {
			t.Fatalf("Parse(.frthink %s) failed: %v", format, err)
		}
		if len(backups) != 1 || backups[0].Project.Title != project.Title {
			t.Fatalf("backups = %+v", backups)
		}
		if backups[0].Translations[0].Project != backups[0].Project.ID {
			t.Fatalf("translation project = %q, want %q", backups[0].Translations[0].Project, backups[0].Project.ID)
		}
	}

	badVersion, _ := json.Marshal(Envelope{Format: ProjectFormat, Version: 2, Compression: CompressionName, Payload: "e30="})
	if _, err := Parse(badVersion); err == nil {
		t.Fatal("expected unsupported envelope version error")
	}
	badComp, _ := json.Marshal(Envelope{Format: ProjectFormat, Version: 1, Compression: "zlib", Payload: "e30="})
	if _, err := Parse(badComp); err == nil {
		t.Fatal("expected unsupported compression error")
	}
	badFormat, _ := json.Marshal(Envelope{Format: "unknown", Version: 1, Compression: CompressionName, Payload: "e30="})
	if _, err := Parse(badFormat); err == nil {
		t.Fatal("expected unsupported format error")
	}
}

func TestPreservedFieldsAndIDRemapping(t *testing.T) {
	project, payload, universe := sampleProject(t)
	now := models.DateFromMillis(1764374400000)

	payload.ContinuationAnchorPrefixHash = "prefix-sha"
	payload.SceneBoundaryOffset = new(42)
	payload.NarrativeSyncOffset = 99
	payload.LastBodyAppendRedo = &models.BodyAppendReceipt{ID: "redo-1", Location: 5, Text: "重做", CreatedAt: now}
	payload.OnlineDistillationCheckpoint = &models.OnlineDistillationCheckpoint{
		SourceHash: "src-hash", InstructionHash: "inst-hash", Start: 120, Stage: 2, Index: 1, Style: "冷峻",
	}
	payload.Messages[1].Model = new("gpt-test")
	payload.Messages[1].VariantReasonings = []string{"r0", "r1"}
	payload.Messages[1].ContextMode = models.MessageContextSummaryOnly
	payload.Messages[1].PrunedSummary = "精简摘要"

	payload.World.Setting = "废土设定"
	payload.World.OpenThreads = []models.PlotThread{{ID: "pt1", Title: "伏笔", Obligation: "回收", Status: models.PlotThreadOpen, UpdatedAt: now}}
	payload.World.ActiveEpistemicGaps = []string{"信息差1"}
	payload.World.LastStateSyncOffset = new(18)
	payload.World.Corpus = []models.CorpusEntry{{ID: "ce1", Title: "短句", Text: "风吹过。", CreatedAt: now}}
	payload.World.CharacterSummaries = []string{"林见：守夜人"}
	payload.World.CharacterGroups = []models.CharacterGroup{{ID: "g1", Name: "主角团", Enabled: true}}
	payload.World.LastRefreshedAt = &now
	payload.World.RefreshedUpTo = 500
	payload.World.AnalysisSourceHash = "ash"
	payload.World.AnalysisSegmentCount = 4
	payload.World.CompletedAnalysisSegments = []int{0, 1}
	payload.World.AnalysisSourceCodePointCount = 1000
	payload.World.AnalysisSegments = []models.CharacterAnalysisSegment{{Index: 0, StartCodePoint: 0, EndCodePoint: 500, ExtractedFields: "{}"}}
	payload.World.AnalysisMergedDraft = &models.CharacterDraft{Name: "林见"}
	payload.World.AnalysisMergedCards = []models.CharacterCard{models.NewCharacterCard("林见")}
	payload.World.AnalysisCharacterBaselineSHA256 = "base-sha"
	payload.World.AnalysisWorldMaterialSHA256 = "mat-sha"
	payload.World.AnalysisWorldRefreshComplete = true

	payload.World.Characters[0].DynamicSnapshot = &models.CharacterDynamicSnapshot{
		Location: "城门", Condition: "警觉", Possessions: []string{"提灯"}, UpdatedAt: now,
	}
	payload.World.Characters[0].SnapshotConflicts = []string{"位置冲突"}
	payload.World.Characters[0].UpdatedAt = now
	payload.World.WorldbookEntries[0].Order = new(3)
	payload.World.WorldbookEntries[0].UpdatedAt = now

	translation := models.NewTranslationSegment("owner", project.ID, models.ContentHash("Hello."), 0, "你好。")
	data, err := ExportProjectJSON(project, payload, universe, "Hello.", []models.TranslationSegment{translation}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	backups, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	got := backups[0]
	if got.Payload.ContinuationAnchorPrefixHash != "prefix-sha" ||
		got.Payload.SceneBoundaryOffset == nil || *got.Payload.SceneBoundaryOffset != 42 ||
		got.Payload.NarrativeSyncOffset != 99 ||
		got.Payload.LastBodyAppendRedo == nil || got.Payload.LastBodyAppendRedo.ID != "redo-1" ||
		got.Payload.OnlineDistillationCheckpoint == nil || got.Payload.OnlineDistillationCheckpoint.Style != "冷峻" {
		t.Fatalf("payload fields lost: %+v", got.Payload)
	}
	msg := got.Payload.Messages[1]
	if msg.Model == nil || *msg.Model != "gpt-test" ||
		len(msg.VariantReasonings) != 2 || msg.VariantReasonings[1] != "r1" ||
		msg.ContextMode != models.MessageContextSummaryOnly || msg.PrunedSummary != "精简摘要" {
		t.Fatalf("message fields lost: %+v", msg)
	}
	w := got.Payload.World
	if w.Setting != "废土设定" || len(w.OpenThreads) != 1 || len(w.ActiveEpistemicGaps) != 1 ||
		w.LastStateSyncOffset == nil || *w.LastStateSyncOffset != 18 ||
		len(w.Corpus) != 1 || len(w.CharacterSummaries) != 1 || len(w.CharacterGroups) != 1 ||
		w.LastRefreshedAt == nil || w.RefreshedUpTo != 500 ||
		w.AnalysisSourceHash != "ash" || w.AnalysisSegmentCount != 4 ||
		len(w.CompletedAnalysisSegments) != 2 || w.AnalysisSourceCodePointCount != 1000 ||
		len(w.AnalysisSegments) != 1 || w.AnalysisMergedDraft == nil ||
		len(w.AnalysisMergedCards) != 1 || w.AnalysisCharacterBaselineSHA256 != "base-sha" ||
		w.AnalysisWorldMaterialSHA256 != "mat-sha" || !w.AnalysisWorldRefreshComplete {
		t.Fatalf("world fields lost: %+v", w)
	}
	if w.Characters[0].DynamicSnapshot == nil || w.Characters[0].DynamicSnapshot.Location != "城门" ||
		len(w.Characters[0].SnapshotConflicts) != 1 || w.Characters[0].UpdatedAt.Millis() != now.Millis() {
		t.Fatalf("character fields lost: %+v", w.Characters[0])
	}
	if w.WorldbookEntries[0].Order == nil || *w.WorldbookEntries[0].Order != 3 ||
		w.WorldbookEntries[0].UpdatedAt.Millis() != now.Millis() {
		t.Fatalf("worldbook fields lost: %+v", w.WorldbookEntries[0])
	}
	if got.Translations[0].Project != got.Project.ID || got.Translations[0].Project == project.ID {
		t.Fatalf("translation project not remapped: got %q, want %q", got.Translations[0].Project, got.Project.ID)
	}

	// Top-level characterGroups fallback + empty universe ID generation + formatVersion 0 compatibility.
	rawMap := map[string]any{
		"formatVersion": 0,
		"projects": []any{map[string]any{
			"projectId": "orig-1",
			"title":     "兼容书",
			"snapshot": map[string]any{
				"characterGroups": []any{map[string]any{"id": "top-g", "name": "顶层分组", "enabled": true}},
				"world":           map[string]any{},
			},
			"universeEntries": []any{map[string]any{"title": "无ID条目", "content": "内容", "enabled": true}},
		}},
	}
	rawBytes, _ := json.Marshal(rawMap)
	compat, err := Parse(rawBytes)
	if err != nil {
		t.Fatalf("formatVersion 0 rejected: %v", err)
	}
	if len(compat[0].Payload.World.CharacterGroups) != 1 || compat[0].Payload.World.CharacterGroups[0].ID != "top-g" {
		t.Fatalf("top-level characterGroups lost: %+v", compat[0].Payload.World.CharacterGroups)
	}
	if len(compat[0].UniverseEntries) != 1 || compat[0].UniverseEntries[0].ID == "" {
		t.Fatalf("universe entry ID not generated: %+v", compat[0].UniverseEntries)
	}
}

// TestRealFixture reads an export produced by the Android client when the path
// is provided. It stays skipped in normal runs because the fixture is too
// large to check in.
func TestRealFixture(t *testing.T) {
	path := os.Getenv("FRTHINK_ARCHIVE_FIXTURE")
	if path == "" {
		t.Skip("set FRTHINK_ARCHIVE_FIXTURE to an Android JSON export")
	}
	backups, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) == 0 {
		t.Fatal("no books in fixture")
	}
	for _, backup := range backups {
		if backup.Project.Title == "" {
			t.Errorf("book %s has no title", backup.Project.ID)
		}
		if backup.Payload.World.Characters == nil || backup.Payload.World.WorldbookEntries == nil {
			t.Errorf("book %s has nil world collections", backup.Project.ID)
		}
	}
	t.Logf("imported %d books", len(backups))
}

func TestProjectArchiveFieldsRoundTrip(t *testing.T) {
	project, payload, universe := sampleProject(t)
	plan := &models.WritingPlan{
		ID:               "wp-1",
		Title:            "第一卷计划",
		Goal:             "完成开篇",
		TotalTargetWords: 12000,
		Enabled:          true,
		Stages: []models.WritingPlanStage{
			{ID: "st-1", Title: "起", Outline: "登场", WordSharePercent: 50, Status: "active"},
			{ID: "st-2", Title: "承", Outline: "冲突", WordSharePercent: 50, Status: "pending"},
		},
	}
	payload.WritingPlan = plan
	payload.WritingPlans = []models.WritingPlan{*plan}
	payload.SelectedStyleSkillID = "style-1"
	payload.TranslationGlossary = []models.TranslationGlossaryEntry{
		{ID: "g1", Source: "灵力", Target: "Spirit", Enabled: new(true)},
		{ID: "g2", Source: "禁用词", Target: "Disabled", Enabled: new(false)},
	}
	payload.World.DistillInstruction = "只保留主要矛盾"
	payload.World.EvidenceFacts = []models.WorldEvidenceFact{
		{ID: "ef-1", Summary: "林默持有玉佩", Quote: "玉佩温热"},
	}
	msg := models.NewChatMessage(models.RoleAssistant, "候选回复")
	msg.Model = new("deepseek-chat")
	msg.NPCNotes = []string{"阿青在旁观察"}
	msg.WritingPlanDraft = plan
	payload.Messages = []models.ChatMessage{msg}

	data, err := ExportProjectJSON(project, payload, universe, "原文", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := unwrapEnvelope(data)
	if err != nil {
		t.Fatal(err)
	}
	var rawDoc struct {
		Projects []struct {
			Snapshot map[string]any `json:"snapshot"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(plain, &rawDoc); err != nil {
		t.Fatal(err)
	}
	if gotGlossary, _ := rawDoc.Projects[0].Snapshot["translationGlossary"].(string); gotGlossary != "灵力=Spirit" {
		t.Fatalf("exported translationGlossary = %#v, want %q", rawDoc.Projects[0].Snapshot["translationGlossary"], "灵力=Spirit")
	}

	parsed, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	got := parsed[0].Payload
	if got.WritingPlan == nil || got.WritingPlan.ID != "wp-1" || len(got.WritingPlans) != 1 {
		t.Fatalf("writingPlan round-trip failed: %+v / %+v", got.WritingPlan, got.WritingPlans)
	}
	if got.SelectedStyleSkillID != "style-1" {
		t.Fatalf("selectedStyleSkillId = %q, want style-1", got.SelectedStyleSkillID)
	}
	if len(got.TranslationGlossary) != 1 || got.TranslationGlossary[0].Source != "灵力" || got.TranslationGlossary[0].Target != "Spirit" {
		t.Fatalf("translationGlossary = %+v", got.TranslationGlossary)
	}
	if got.World.DistillInstruction != "只保留主要矛盾" {
		t.Fatalf("distillInstruction = %q", got.World.DistillInstruction)
	}
	if len(got.World.EvidenceFacts) != 1 || got.World.EvidenceFacts[0].ID != "ef-1" {
		t.Fatalf("evidenceFacts = %+v", got.World.EvidenceFacts)
	}
	if len(got.Messages) != 1 || got.Messages[0].Model == nil || *got.Messages[0].Model != "deepseek-chat" {
		t.Fatalf("message modelId round-trip failed: %+v", got.Messages)
	}
	if got.Messages[0].WritingPlanDraft == nil || got.Messages[0].WritingPlanDraft.ID != "wp-1" {
		t.Fatalf("writingPlanDraft round-trip failed: %+v", got.Messages[0].WritingPlanDraft)
	}
	if len(got.Messages[0].NPCNotes) != 1 || got.Messages[0].NPCNotes[0] != "阿青在旁观察" {
		t.Fatalf("npcNotes round-trip failed: %+v", got.Messages[0].NPCNotes)
	}

	// Verify array glossary import compatibility and legacy message.model fallback.
	legacyJSON := `{
		"formatVersion": 1,
		"projects": [{
			"title": "Legacy",
			"snapshot": {
				"schemaVersion": 1,
				"translationGlossary": [{"source": "宗门", "target": "Sect"}],
				"messages": [{"id": "m1", "kind": "ASSISTANT", "content": "hi", "model": "legacy-model"}]
			}
		}]
	}`
	legacyParsed, err := Parse([]byte(legacyJSON))
	if err != nil {
		t.Fatal(err)
	}
	if g := legacyParsed[0].Payload.TranslationGlossary; len(g) != 1 || g[0].Source != "宗门" || g[0].Target != "Sect" {
		t.Fatalf("array glossary import = %+v", g)
	}
	if m := legacyParsed[0].Payload.Messages; len(m) != 1 || m[0].Model == nil || *m[0].Model != "legacy-model" {
		t.Fatalf("legacy model fallback = %+v", m)
	}
}

func TestExtendedCharacterWorldbookAndTranslationChunkHashRoundTrip(t *testing.T) {
	project := models.NewProject("Extended Fields")
	payload := models.NewProjectPayload()
	payload.World.Characters = []models.CharacterCard{{
		ID:                "c-ext",
		Name:              "林晚",
		VoiceSamples:      []string{"“慢一点，听我说。”", "“我自有分寸。”"},
		PortraitPath:      "portraits/linwan.png",
		PortraitVariants:  []models.PortraitVariant{{ID: "v1", Label: "战损", Trigger: "受伤", PortraitPath: "portraits/linwan_hurt.png"}},
		Schedule:          []models.CharacterScheduleSlot{{Slot: "morning", LocationID: "loc-1", Activity: "巡视"}},
		InitialIntent:     "查明真相",
		SocialTendency:    "谨慎",
		Initiative:        "主动",
		InitialImpression: "沉稳可靠",
	}}
	payload.World.WorldbookEntries = []models.WorldbookEntry{{
		ID:                         "w-ext",
		Title:                      "雾港规则",
		Body:                       "入夜后不得独自靠近灯塔。",
		Enabled:                    true,
		RoleplayMountMode:          "scene",
		RoleplaySummary:            "雾港夜间禁忌",
		RoleplayKeywords:           []string{"雾港", "灯塔"},
		RoleplayLocationIDs:        []string{"loc-harbor"},
		RoleplayCharacterIDs:       []string{"c-ext"},
		RoleplayStickyTurns:        3,
		RoleplayTriggerProbability: 80,
	}}
	srcHash := models.ContentHash("source chunk text")
	chunkHash := models.ContentHash("译文内容")
	segments := []models.TranslationSegment{{
		ID:         "t-1",
		Owner:      "owner-1",
		Project:    project.ID,
		Target:     models.DefaultTranslationTarget,
		SourceHash: srcHash,
		ChunkHash:  chunkHash,
		Segment:    0,
		Payload:    "译文内容",
	}}

	data, err := ExportProjectJSON(project, payload, nil, "source chunk text", segments, nil, nil)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if got := archiveTranslation(segments[0]); got.ChunkHash != chunkHash || got.SourceHash != srcHash {
		t.Fatalf("archiveTranslation hashes = chunk %q source %q, want %q / %q", got.ChunkHash, got.SourceHash, chunkHash, srcHash)
	}

	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("parsed len = %d, want 1", len(parsed))
	}
	if len(parsed[0].Translations) != 1 ||
		parsed[0].Translations[0].ChunkHash != chunkHash ||
		parsed[0].Translations[0].SourceHash != srcHash {
		t.Fatalf("translation hashes lost in round-trip: %+v", parsed[0].Translations)
	}
	gotCard := parsed[0].Payload.World.Characters[0]
	if gotCard.PortraitPath != "portraits/linwan.png" ||
		len(gotCard.VoiceSamples) != 2 ||
		len(gotCard.PortraitVariants) != 1 || gotCard.PortraitVariants[0].ID != "v1" ||
		len(gotCard.Schedule) != 1 || gotCard.Schedule[0].LocationID != "loc-1" ||
		gotCard.InitialIntent != "查明真相" ||
		gotCard.SocialTendency != "谨慎" ||
		gotCard.Initiative != "主动" ||
		gotCard.InitialImpression != "沉稳可靠" {
		t.Fatalf("character extended fields mismatch: %+v", gotCard)
	}
	gotWB := parsed[0].Payload.World.WorldbookEntries[0]
	if gotWB.RoleplayMountMode != "scene" ||
		gotWB.RoleplaySummary != "雾港夜间禁忌" ||
		len(gotWB.RoleplayKeywords) != 2 ||
		len(gotWB.RoleplayLocationIDs) != 1 || gotWB.RoleplayLocationIDs[0] != "loc-harbor" ||
		len(gotWB.RoleplayCharacterIDs) != 1 || gotWB.RoleplayCharacterIDs[0] != "c-ext" ||
		gotWB.RoleplayStickyTurns != 3 ||
		gotWB.RoleplayTriggerProbability != 80 {
		t.Fatalf("worldbook roleplay fields mismatch: %+v", gotWB)
	}
}

func TestTranslationArchiveChunkHashFallsBackToSourceHash(t *testing.T) {
	srcHash := models.ContentHash("legacy source")
	segment := models.TranslationSegment{
		ID:         "legacy-1",
		Owner:      "owner",
		Project:    "project",
		Target:     models.DefaultTranslationTarget,
		SourceHash: srcHash,
		Segment:    0,
		Payload:    "旧译文",
	}
	if exported := archiveTranslation(segment); exported.ChunkHash != srcHash {
		t.Fatalf("export fallback ChunkHash = %q, want %q", exported.ChunkHash, srcHash)
	}
	imported, ok := importArchivedTranslation(archivedTranslation{
		ID: "legacy-1", Owner: "owner", Project: "project", Target: models.DefaultTranslationTarget,
		SourceHash: srcHash, Payload: "旧译文",
	})
	if !ok || imported.ChunkHash != srcHash || imported.SourceHash != srcHash {
		t.Fatalf("import fallback = %+v ok=%v", imported, ok)
	}
}

func TestBodyPromptRangeRoundTrip(t *testing.T) {
	project, payload, universe := sampleProject(t)
	start, end := 12, 345
	payload.BodyPromptStartCodePoint = &start
	payload.BodyPromptEndCodePoint = &end
	payload.BodyPromptTailCodePoints = 1234

	data, err := ExportProjectJSON(project, payload, universe, "", nil, nil, nil)
	if err != nil {
		t.Fatalf("ExportProjectJSON: %v", err)
	}
	plain, err := unwrapEnvelope(data)
	if err != nil {
		t.Fatalf("unwrapEnvelope: %v", err)
	}
	if !strings.Contains(string(plain), `"bodyPromptStartCodePoint": 12`) ||
		!strings.Contains(string(plain), `"bodyPromptEndCodePoint": 345`) {
		t.Fatalf("snapshot missing custom body prompt range: %s", plain)
	}

	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("parsed len = %d, want 1", len(parsed))
	}
	got := parsed[0].Payload
	if got.BodyPromptStartCodePoint == nil || *got.BodyPromptStartCodePoint != 12 {
		t.Fatalf("BodyPromptStartCodePoint = %v, want 12", got.BodyPromptStartCodePoint)
	}
	if got.BodyPromptEndCodePoint == nil || *got.BodyPromptEndCodePoint != 345 {
		t.Fatalf("BodyPromptEndCodePoint = %v, want 345", got.BodyPromptEndCodePoint)
	}
	if got.BodyPromptTailCodePoints != 1234 {
		t.Fatalf("BodyPromptTailCodePoints = %d, want 1234", got.BodyPromptTailCodePoints)
	}
}

func TestExportConvertsRoleplayArchiveToAndroidFormat(t *testing.T) {
	project, payload, universe := sampleProject(t)
	w := roleplay.World{
		Enabled:          true,
		PlayerLocationID: "loc_1",
		Facts:            []roleplay.WorldFact{{ID: "f1", Type: "clue", Summary: "线索一"}},
		Numbers:          []roleplay.SceneNumber{{ID: "hp", Name: "体力", Value: 80, Min: 0, Max: 100}},
		Variables:        []roleplay.SceneVariable{{ID: "mood", Name: "氛围", Value: "紧张"}},
		Mailbox:          []roleplay.PhoneMessage{{ID: "m1", Sender: "c1", Recipient: "player", Text: "来了吗"}},
	}
	w.Normalize()
	rawRP, err := roleplay.EncodeArchive(roleplay.Archive{
		FormatVersion: roleplay.ArchiveFormatV2,
		ActiveID:      "s1",
		Sessions:      []roleplay.Session{{ID: "s1", Title: "主线", World: w}},
		World:         w,
	})
	if err != nil {
		t.Fatalf("EncodeArchive: %v", err)
	}

	exported, err := ExportProjectWithRoleplayJSON(project, payload, universe, "", nil, nil, nil, rawRP)
	if err != nil {
		t.Fatalf("ExportProjectWithRoleplayJSON: %v", err)
	}
	backups, err := Parse(exported)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	var wire struct {
		FormatVersion int `json:"formatVersion"`
		Sessions      []struct {
			World struct {
				Facts          map[string]string `json:"facts"`
				Numbers        map[string]int    `json:"numbers"`
				VariableValues map[string]string `json:"variableValues"`
				Mailbox        struct {
					Messages []roleplay.PhoneMessage `json:"messages"`
				} `json:"mailbox"`
			} `json:"world"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(backups[0].RoleplayArchive, &wire); err != nil {
		t.Fatalf("exported roleplayArchive not Android format: %v", err)
	}
	if wire.FormatVersion != roleplay.ArchiveFormatV1 {
		t.Fatalf("formatVersion = %d, want 1", wire.FormatVersion)
	}
	gotW := wire.Sessions[0].World
	if gotW.Facts["f1"] != "线索一" || gotW.Numbers["hp"] != 80 || gotW.VariableValues["mood"] != "紧张" || len(gotW.Mailbox.Messages) != 1 {
		t.Fatalf("unexpected exported android world: %+v", gotW)
	}

	// Opaque/corrupted raw payload must be preserved unchanged.
	opaque := json.RawMessage(`{"opaque":"keep-me"}`)
	expOpaque, err := ExportProjectWithRoleplayJSON(project, payload, universe, "", nil, nil, nil, opaque)
	if err != nil {
		t.Fatalf("ExportProjectWithRoleplayJSON(opaque): %v", err)
	}
	parsedOpaque, err := Parse(expOpaque)
	if err != nil {
		t.Fatalf("Parse(opaque): %v", err)
	}
	if !strings.Contains(string(parsedOpaque[0].RoleplayArchive), `"opaque"`) {
		t.Fatalf("opaque roleplayArchive was not preserved: %s", parsedOpaque[0].RoleplayArchive)
	}
}
