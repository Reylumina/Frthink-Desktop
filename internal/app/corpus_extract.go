package app

import (
	"context"
	"fmt"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/runtime"
)

// Extract extracts reusable sentences from pasted text into the selected corpus
// library using prompts.CorpusMessages (P56/P58).
func (c *corpusController) Extract(libraryID, rawDraft string) {
	if c.task.Active() {
		c.host.Toast("语料提取正在进行中…")
		return
	}
	fragments := models.SplitCorpusFragments(rawDraft, models.CorpusFragmentMaxRunes)
	if len(fragments) == 0 {
		c.host.Toast("先粘贴要提取的文本片段")
		return
	}
	c.runExtraction(libraryID, fragments, nil, "manual-extract")
}

// ExtractSession mirrors Android's task:corpus flow: it scans unprocessed
// assistant bubbles in the active book, extracts reusable lines, and records
// processedKeys so the same bubble is not re-sent.
func (c *corpusController) ExtractSession(libraryID string) {
	if c.task.Active() {
		c.host.Toast("语料提取正在进行中…")
		return
	}
	s := c.host.Session()
	if s == nil {
		c.host.Toast("先打开一本书项目")
		return
	}
	library, ok := c.findLibrary(libraryID)
	if !ok {
		return
	}
	fragments, keys := models.CollectSessionCorpusFragments(s.Payload.Messages, library.ProcessedKeys)
	if len(fragments) == 0 {
		c.host.Toast("当前书没有未提取的 AI 对话片段")
		return
	}
	c.runExtraction(libraryID, fragments, keys, s.Project.ID)
}

func (c *corpusController) runExtraction(libraryID string, fragments, processedKeys []string, sourceLabel string) {
	provider, key, ok := c.host.readyProvider(c.host.settingsDocument().ActiveProvider())
	if !ok {
		return
	}
	library, ok := c.findLibrary(libraryID)
	if !ok {
		return
	}

	c.invalidate()
	providerCopy := provider.Clone()
	settingsCopy := c.host.settingsDocument().Clone()
	libraryCopy := library.Clone()
	run := corpusExtractionRun{libraryID: libraryID, processedKeys: processedKeys, started: time.Now()}
	runSlotTask(c.host, &c.task, taskrun.KindCorpusExtract, "语料提取", 120*time.Second, func(ctx context.Context, _ uint64) (workflow.CorpusExtractResult, error) {
		res := c.host.providerRuntime().RunCorpusExtract(ctx, settingsCopy, providerCopy, key, libraryCopy, fragments, sourceLabel)
		return res, res.Err
	}, func(outcome slotTaskResult[workflow.CorpusExtractResult]) {
		c.finishExtraction(run, outcome)
	})
}

type corpusExtractionRun struct {
	libraryID     string
	processedKeys []string
	started       time.Time
}

func (c *corpusController) finishExtraction(run corpusExtractionRun, outcome slotTaskResult[workflow.CorpusExtractResult]) {
	res := outcome.Value
	if !outcome.Current || (outcome.Err != nil && outcome.Canceled) {
		if outcome.Current {
			c.host.taskRegistry().Cancel(taskrun.KindCorpusExtract, outcome.Run)
		}
		c.invalidate()
		return
	}
	if outcome.Err != nil {
		c.failExtraction(run, outcome)
		return
	}
	target := c.findLibraryPtr(run.libraryID)
	if target == nil {
		c.host.taskRegistry().Fail(taskrun.KindCorpusExtract, outcome.Run, "目标语料库不存在")
		c.invalidate()
		return
	}
	c.host.recordDiagnostic(models.DiagnosticEvent{
		Operation: "corpus_extract",
		Stage:     "complete",
		Result:    "ok",
		Completed: len(res.Entries),
		ElapsedMs: time.Since(run.started).Milliseconds(),
	})
	if len(res.Entries) > 0 {
		target.Entries = append(target.Entries, res.Entries...)
	}
	if len(run.processedKeys) > 0 {
		target.ProcessedKeys = runtime.AppendUnique(target.ProcessedKeys, run.processedKeys...)
	}
	if len(res.Entries) > 0 || len(run.processedKeys) > 0 {
		c.Save()
	}
	c.completeExtraction(outcome.Run, len(res.Entries))
	c.invalidate()
}

func (c *corpusController) failExtraction(run corpusExtractionRun, outcome slotTaskResult[workflow.CorpusExtractResult]) {
	res := outcome.Value
	c.host.taskRegistry().Fail(taskrun.KindCorpusExtract, outcome.Run, outcome.Err.Error())
	c.host.recordDiagnostic(models.DiagnosticEvent{
		Operation: "corpus_extract",
		Stage:     res.Stage,
		Result:    "error",
		Failure:   outcome.Err.Error(),
		ElapsedMs: time.Since(run.started).Milliseconds(),
	})
	if res.Stage == "parse" {
		c.host.Error("解析语料结果失败：" + outcome.Err.Error())
	} else {
		c.host.Error("语料提取失败：" + outcome.Err.Error())
	}
	c.invalidate()
}

func (c *corpusController) completeExtraction(run uint64, count int) {
	if count == 0 {
		c.host.taskRegistry().Complete(taskrun.KindCorpusExtract, run, "未发现符合规则的新语料")
		c.host.Toast("未发现符合规则的新语料")
		return
	}
	c.extractDraft = ""
	msg := fmt.Sprintf("已提取 %d 条语料", count)
	c.host.taskRegistry().Complete(taskrun.KindCorpusExtract, run, msg)
	c.host.Toast(msg)
}

// StopExtract cancels an in-flight extraction without reporting its
// cancelled request as a failure.
func (c *corpusController) StopExtract() {
	if !c.task.Active() {
		return
	}
	c.task.Stop()
	c.host.taskRegistry().Cancel(taskrun.KindCorpusExtract, 0)
	c.host.Toast("已停止语料提取")
	c.invalidate()
}

func (c *corpusController) findLibrary(id string) (models.CorpusLibrary, bool) {
	for _, library := range c.host.settingsDocument().CorpusLibraries {
		if library.ID == id {
			return library, true
		}
	}
	return models.CorpusLibrary{}, false
}

func (c *corpusController) findLibraryPtr(id string) *models.CorpusLibrary {
	libs := c.host.settingsDocument().CorpusLibraries
	for i := range libs {
		if libs[i].ID == id {
			return &libs[i]
		}
	}
	return nil
}
