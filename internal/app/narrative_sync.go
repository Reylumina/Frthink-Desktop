package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

const (
	narrativeSyncChunkRunes = 6000
	narrativeSyncMinRunes   = 3000
)

// syncChunkEnd chooses the end of one chunk, preferring a paragraph break in
// the back half so a model call does not start in the middle of a sentence.
func syncChunkEnd(runes []rune, start, size int) int {
	if start >= len(runes) {
		return len(runes)
	}
	end := start + size
	if end >= len(runes) {
		return len(runes)
	}
	for i := end; i > start+size/2; i-- {
		if i < len(runes) && runes[i] == '\n' {
			return i + 1
		}
		if runes[i-1] == '\n' {
			return i
		}
	}
	return end
}

func (a *App) narrativeSyncControl(c *ui.Context, s *Session) {
	theme := c.Theme()
	total := s.manuscriptOffset() + utf16Length(s.Editor.String())
	if s.BodyWindow != nil {
		total = s.BodyWindow.TotalUTF16
	}
	offset := s.Payload.NarrativeSyncOffset
	if offset > total {
		offset = total
	}
	ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
		if a.narrativeSyncing {
			ui.Spinner(c)
		}
		ui.Text(c, fmt.Sprintf("整书进度：%s / %s 字", formatCount(offset), formatCount(total))).
			FontSize(TypeCaptionSize).TextColor(theme.TextMuted).Grow(1).FontFeatures("tnum")
	})
	if total > 0 && offset > 0 {
		// The bar shows how much of the book has been read, which the text beside it says
		// in words; a long book makes the number alone hard to place. At zero it would read
		// as a rule under the card, so it stays away until there is progress.
		ui.Progress(c, min(float64(offset)/float64(total), 1)).Height(4).FillWidth()
	}
	if a.narrativeSyncStatus != "" {
		ui.Text(c, a.narrativeSyncStatus).FontSize(TypeCaptionSize).TextColor(theme.TextMuted)
	}
}

func (a *App) startNarrativeSync(s *Session) {
	if a.narrativeSyncing || a.narrativeExtracting || a.entityExtracting {
		return
	}
	if s.NarrativeError != "" || s.NarrativeGraphError != "" {
		a.Toast("剧情线读取失败，先修好再同步")
		return
	}
	provider := a.narrativeSyncProvider()
	if provider == nil {
		a.Toast("先在设置里添加 AI 服务商")
		return
	}
	key := a.providerAPIKey(provider)
	if key == "" {
		a.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}
	full, err := s.FullManuscript(a)
	if err != nil {
		a.Toast("读取正文失败：" + err.Error())
		return
	}
	if strings.TrimSpace(full) == "" {
		a.Toast("正文还没有内容")
		return
	}
	runes := []rune(full)
	totalUnits := utf16Length(full)
	offset := s.Payload.NarrativeSyncOffset
	if offset >= totalUnits {
		s.Payload.NarrativeSyncOffset = 0
		offset = 0
	}
	startByte := byteOffsetForUTF16(full, offset)
	startRune := len([]rune(full[:startByte]))

	a.narrativeSyncing = true
	a.narrativeSyncRun++
	run := a.narrativeSyncRun
	a.narrativeSyncStatus = "正在整本同步…"
	ctx, cancel := context.WithCancel(context.Background())
	a.narrativeSyncStop = cancel
	client := a.newProviderClient(provider, key)
	baseUnits := offset

	go func() {
		defer cancel()
		// The pages this run adds or changes are the candidates the merge round compares
		// against the rest of the archive, as the iOS sync engine does.
		touched := make([]string, 0, 8)
		touchedSeen := make(map[string]bool, 8)
		for start := startRune; start < len(runes); {
			if ctx.Err() != nil {
				break
			}
			end := syncChunkEnd(runes, start, narrativeSyncChunkRunes)
			chunk := string(runes[start:end])
			chunkUnits := utf16Length(chunk)
			var pages []narrative.EntityPage
			var threads []narrative.ProspectiveThread
			a.runOnUI(func() {
				pages, threads = extractionContext(s)
			})
			request := llm.NewRequest(provider.ResolvedModel(), narrative.BuildExtractionMessages(chunk, pages, threads))
			request.Stream = false
			request.Temperature = provider.Temperature
			request.MaxTokens = provider.MaxTokens
			if request.MaxTokens <= 0 {
				request.MaxTokens = 4096
			}
			request.FailOnLength = true
			raw, err := client.Complete(ctx, request)
			if err != nil {
				a.Update(func() {
					if a.session != s || a.narrativeSyncRun != run {
						return
					}
					a.narrativeSyncing = false
					a.narrativeSyncStatus = "整书同步已停止：" + err.Error()
					a.Invalidate()
				})
				return
			}
			nodeID := models.NewID()
			applyErr := a.applySyncChunk(s, run, nodeID, raw, chunk, baseUnits, &touched, touchedSeen)
			if applyErr != nil {
				if !errors.Is(applyErr, context.Canceled) {
					a.Update(func() {
						a.narrativeSyncing = false
						a.Invalidate()
					})
				}
				return
			}
			baseUnits += chunkUnits
			start = end
			if ctx.Err() != nil {
				break
			}
		}
		// The merge round runs after the extraction, on the pages this sync touched, and
		// its own requests report through the same status line.
		mergedDuplicates := a.dedupeEntitiesAfterSync(ctx, client, provider, s, run, touched)
		a.Update(func() {
			if a.session != s || a.narrativeSyncRun != run {
				return
			}
			a.narrativeSyncing = false
			if ctx.Err() == context.Canceled {
				a.narrativeSyncStatus = "整书同步已停止"
			} else {
				a.narrativeSyncStatus = fmt.Sprintf("整书同步完成，共 %s 字，合并 %d 条重复档案", formatCount(baseUnits), mergedDuplicates)
				a.autoConsolidateAfterSync(s)
			}
			a.Invalidate()
		})
	}()
}

// applySyncChunk parses one chunk's answer and commits it as a node. It runs on the UI
// thread, records the pages the chunk touched for the merge round, and returns the reason
// the run has to stop.
func (a *App) applySyncChunk(s *Session, run int, nodeID, raw, chunk string, baseUnits int, touched *[]string, touchedSeen map[string]bool) error {
	var applyErr error
	a.runOnUI(func() {
		if a.session != s || a.narrativeSyncRun != run {
			applyErr = context.Canceled
			return
		}
		result, err := narrative.ParseDelta(raw, chunk, nodeID, 0, baseUnits, sortedEntityPages(s.NarrativeState), models.Now())
		if err != nil {
			applyErr = err
			a.narrativeSyncStatus = "整书同步失败：" + err.Error()
			a.narrativeSyncing = false
			return
		}
		if result.Delta.Empty() {
			return
		}
		for _, page := range result.Delta.EntityPageUpserts {
			noteTouchedPage(touched, touchedSeen, page)
		}
		parent := s.NarrativeGraph.HeadNodeID
		s.ApplyNarrativeNode(a, narrative.PlotNode{
			ID: nodeID, ParentID: &parent, BranchLabel: "整书同步",
			Summary: fmt.Sprintf("同步：事实 %d / 伏笔 %d",
				len(result.Delta.FactEvents), len(result.Delta.ThreadEvents)),
			SecondaryCausalParentIDs: []string{}, Delta: result.Delta, CreatedAt: models.Now(),
		})
		chunkUnits := utf16Length(chunk)
		s.Payload.NarrativeSyncOffset = baseUnits + chunkUnits
		s.scheduleSave(a)
		a.narrativeSyncStatus = fmt.Sprintf("已同步 %s / %s 字", formatCount(baseUnits+chunkUnits), formatCount(s.manuscriptOffset()+utf16Length(s.Editor.String())))
		a.Invalidate()
	})
	return applyErr
}

// noteTouchedPage records a page this sync added or changed, so the merge round knows
// which pages are the new ones. It is a list and a set because the order of the prompt
// follows the first appearance of a page.
func noteTouchedPage(touched *[]string, seen map[string]bool, page narrative.EntityPage) {
	if seen[page.ID] {
		return
	}
	seen[page.ID] = true
	*touched = append(*touched, page.ID)
}

func extractionContext(s *Session) ([]narrative.EntityPage, []narrative.ProspectiveThread) {
	pages := sortedEntityPages(s.NarrativeState)
	threads := make([]narrative.ProspectiveThread, 0)
	for _, thread := range s.NarrativeState.Threads {
		if !thread.State.IsTerminal() {
			threads = append(threads, thread)
		}
	}
	return pages, threads
}

func (a *App) autoConsolidateAfterSync(s *Session) {
	if a.pyramidConsolidating || s == nil {
		return
	}
	pyramid := s.NarrativeState.Pyramid
	if narrative.SceneRollupNeeded(pyramid) {
		a.consolidatePyramid(s, false)
		return
	}
	if narrative.VolumeRollupNeeded(pyramid) {
		a.consolidatePyramid(s, true)
	}
}

func (a *App) stopNarrativeSync() {
	if a.narrativeSyncStop != nil {
		a.narrativeSyncStop()
		a.narrativeSyncStop = nil
	}
	a.narrativeSyncRun++
	a.narrativeSyncing = false
	a.narrativeSyncStatus = "整书同步已停止"
}
