package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// characterDraft is the arguments of the create_character_card tool, using
// the same snake_case keys the Android prompt requests.
type characterDraft struct {
	Name                  string   `json:"name"`
	Identity              string   `json:"identity"`
	Personality           string   `json:"personality"`
	Voice                 string   `json:"voice"`
	Goals                 string   `json:"goals"`
	Boundaries            string   `json:"boundaries"`
	PersonalMemory        string   `json:"personal_memory"`
	RelationshipAttitudes string   `json:"relationship_attitudes"`
	Aliases               []string `json:"aliases"`
	CustomEntries         []struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	} `json:"custom_entries"`
}

// characterCardFromToolCall turns the one tool call the character ingest
// prompt may return into a world character card.
func characterCardFromToolCall(call models.LLMToolCall) (models.CharacterCard, error) {
	if call.FunctionName != prompts.CreateCharacterCardTool.Name {
		return models.CharacterCard{}, fmt.Errorf("模型返回了未知工具 %q", call.FunctionName)
	}
	raw := strings.TrimSpace(call.Arguments)
	if raw == "" || raw == "{}" {
		return models.CharacterCard{}, errors.New("人物卡工具返回空响应")
	}
	var draft characterDraft
	if err := json.Unmarshal([]byte(raw), &draft); err != nil {
		return models.CharacterCard{}, fmt.Errorf("人物卡 JSON 无法解析：%w", err)
	}
	name := strings.TrimSpace(draft.Name)
	if name == "" {
		return models.CharacterCard{}, errors.New("人物卡姓名不能为空")
	}
	card := models.NewCharacterCard(name)
	card.Identity = strings.TrimSpace(draft.Identity)
	card.Personality = strings.TrimSpace(draft.Personality)
	card.Voice = strings.TrimSpace(draft.Voice)
	card.Goals = strings.TrimSpace(draft.Goals)
	card.Boundaries = strings.TrimSpace(draft.Boundaries)
	card.PersonalMemory = strings.TrimSpace(draft.PersonalMemory)
	card.RelationshipAttitudes = strings.TrimSpace(draft.RelationshipAttitudes)
	card.Aliases = models.AliasesExceptName(models.CleanAliases(draft.Aliases), name)
	for _, entry := range draft.CustomEntries {
		title := strings.TrimSpace(entry.Name)
		body := strings.TrimSpace(entry.Content)
		if title == "" || body == "" {
			continue
		}
		card.CustomEntries = append(card.CustomEntries, models.CharacterCardCustomEntry{
			ID:    models.NewID(),
			Title: title,
			Body:  body,
		})
	}
	return card, nil
}

// mergeCharacterCard adds an extracted card to the book. A card that shares a
// canonical name or alias is updated in place, so its id, memories, dynamic
// snapshot and group survive the refresh; an incoming empty field keeps the
// text the author already had.
func mergeCharacterCard(world *models.WorldBook, card models.CharacterCard) (models.CharacterCard, bool) {
	index := models.WorldCharacterIndex(world.Characters, card.Name, card.Aliases)
	if index < 0 {
		card.Aliases = models.AliasesExceptName(models.CleanAliases(card.Aliases), card.Name)
		card.UpdatedAt = models.Now()
		world.Characters = append(world.Characters, card)
		return card, false
	}
	existing := &world.Characters[index]
	card.ID = existing.ID
	card.Name = existing.Name
	card.Memories = existing.Memories
	card.DynamicSnapshot = existing.DynamicSnapshot
	card.GroupID = existing.GroupID
	card.Enabled = existing.Enabled
	card.Aliases = models.MergeAliases(existing.Aliases, models.AliasesExceptName(models.CleanAliases(card.Aliases), existing.Name))
	card.Identity = preferText(card.Identity, existing.Identity)
	card.Personality = preferText(card.Personality, existing.Personality)
	card.Voice = preferText(card.Voice, existing.Voice)
	card.Goals = preferText(card.Goals, existing.Goals)
	card.Boundaries = preferText(card.Boundaries, existing.Boundaries)
	card.PersonalMemory = preferText(card.PersonalMemory, existing.PersonalMemory)
	card.RelationshipAttitudes = preferText(card.RelationshipAttitudes, existing.RelationshipAttitudes)
	card.CustomEntries = mergeCardEntries(existing.CustomEntries, card.CustomEntries)
	card.UpdatedAt = models.Now()
	*existing = card
	return card, true
}

// preferText keeps the incoming field when the model returned one, and the
// author's existing text when it did not.
func preferText(incoming, existing string) string {
	if strings.TrimSpace(incoming) == "" {
		return existing
	}
	return incoming
}

// mergeCardEntries keeps the author's entry ids and updates an entry whose
// title matches, so a repeated ingest does not duplicate a custom field.
func mergeCardEntries(existing, incoming []models.CharacterCardCustomEntry) []models.CharacterCardCustomEntry {
	out := append([]models.CharacterCardCustomEntry(nil), existing...)
	index := make(map[string]int, len(out))
	for i := range out {
		index[models.NormalizeEntityName(out[i].Title)] = i
	}
	for _, entry := range incoming {
		key := models.NormalizeEntityName(entry.Title)
		if key == "" {
			continue
		}
		if i, ok := index[key]; ok {
			if strings.TrimSpace(entry.Body) != "" {
				out[i].Body = entry.Body
			}
			continue
		}
		index[key] = len(out)
		out = append(out, entry)
	}
	return out
}

// stopCharacterIngest cancels the in-flight extraction and invalidates its
// callback so a late reply cannot land after the stop.
func (a *App) stopCharacterIngest() {
	a.ingestTask.stop()
	a.Invalidate()
	a.Toast("已停止人物卡入库")
}

// characterIngestRow shows the in-flight extraction above the composer.
func (a *App) characterIngestRow() {
	if !a.ingestTask.active() {
		return
	}
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		ui.Icon(iconSpark).Style(
			style.Width(12),
			style.Height(12),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
		)
		ui.Text("人物卡入库中…").Style(
			style.FontSize(TypeCaptionSize),
			style.Grow(1),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		textAction("停止").OnClick(func() {
			a.stopCharacterIngest()
		})
	})
}

const minCharacterIngestTokens = 4096

// characterIngestRequest builds the single-shot tool call request for
// character card extraction. Thinking is disabled so reasoning models do not
// burn the token budget or conflict with forced tool_choice.
func characterIngestRequest(model, content string, providerMaxTokens int) llm.Request {
	request := llm.NewRequest(model, prompts.CharacterIngestMessages(content))
	request.Stream = false
	request.Tools = []models.LLMToolDefinition{prompts.CreateCharacterCardTool}
	request.ToolChoiceName = prompts.CreateCharacterCardTool.Name
	request.MaxTokens = max(providerMaxTokens, minCharacterIngestTokens)
	thinking := false
	request.Thinking = &thinking
	request.FailOnLength = true
	return request
}

// ingestCharacterCard asks the active provider to turn one writer reply into
// a character card through the create_character_card tool.
func (a *App) ingestCharacterCard(s *Session, message models.ChatMessage) {
	if s == nil || a.ingestTask.active() {
		return
	}
	content := strings.TrimSpace(message.Content())
	if content == "" {
		a.Toast("这条回复没有可提取的正文")
		return
	}
	provider := a.settings.ActiveProvider()
	if provider == nil {
		a.Toast("先在设置里添加 AI 服务商")
		return
	}
	key := a.providerAPIKey(provider)
	if key == "" && !isLoopbackBaseURL(provider.BaseURLForDisplay()) {
		a.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}

	ctx, run, cancel := a.ingestTask.start(a.lifecycleContext())
	client := a.newProviderClient(provider, key)
	model := provider.ResolvedModel()
	maxTokens := provider.MaxTokens
	a.Toast("人物卡入库中…")
	a.Invalidate()

	go func() {
		defer cancel()
		request := characterIngestRequest(model, content, maxTokens)
		calls, err := client.CompleteToolCall(ctx, request)

		a.Update(func() {
			current := a.ingestTask.current(run)
			if current {
				a.ingestTask.finish(run)
			}
			if a.session != s || !current {
				a.Invalidate()
				return
			}
			a.Invalidate()
			if ctx.Err() == context.Canceled {
				return
			}
			if err != nil {
				a.Error("人物卡提取失败：" + err.Error())
				return
			}
			if len(calls) == 0 {
				a.Error("人物卡工具没有返回调用")
				return
			}
			card, parseErr := characterCardFromToolCall(calls[0])
			if parseErr != nil {
				a.Error("人物卡提取失败：" + parseErr.Error())
				return
			}
			summary := fmt.Sprintf("将从回复提取的人物卡「%s」写入世界书，是否批准？", card.Name)
			a.requestAgentApproval("world", summary, func() {
				if a.session != s {
					return
				}
				card, updated := mergeCharacterCard(&s.Payload.World, card)
				s.SaveNow(a)
				a.Invalidate()
				if updated {
					a.Toast("已更新人物卡：" + card.Name)
				} else {
					a.Toast("已提取人物卡：" + card.Name)
				}
			})
		})
	}()
}
