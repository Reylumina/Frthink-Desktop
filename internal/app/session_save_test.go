package app

import (
	"testing"
	"time"

	"frthink/internal/core/models"
)

// waitFor polls until cond holds, so a test can observe an asynchronous save
// without sleeping for a fixed period.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s did not happen within 3s", what)
}

func TestSaveAsyncWritesInTheBackground(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	s := a.session
	s.Editor.Set("第一章 灯\n\n雨落在铁皮屋顶上。")
	s.Sync(a)

	s.SaveAsync(a)
	waitFor(t, "the payload to carry the edit", func() bool {
		payload, err := a.store.LoadPayload(s.Project.ID)
		return err == nil && payload.Manuscript == "第一章 灯\n\n雨落在铁皮屋顶上。"
	})
	waitFor(t, "the saving flag to clear", func() bool {
		a.Update(func() {})
		return !s.saving
	})
	if s.lastSaved.IsZero() {
		t.Fatal("no save time recorded")
	}
	if s.WordCount == 0 {
		t.Fatal("word count not applied")
	}
}

func TestSaveAsyncCoalescesOneWriteAtATime(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	s := a.session
	s.Editor.Set("第一章 灯")
	s.Sync(a)

	// Pretend a write is already running: the next request must be remembered,
	// not started, so two goroutines never encrypt the same book at once.
	a.Update(func() { s.saving = true })
	s.SaveAsync(a)
	if !s.savePending {
		t.Fatal("a save during a running write was dropped")
	}
	if _, err := a.store.LoadPayload(s.Project.ID); err != nil {
		t.Fatalf("payload lost: %v", err)
	}
}

func TestSaveNowStillWritesSynchronously(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	s := a.session
	s.Editor.Set("第二章 门\n\n门外有人停下。")
	s.SaveNow(a)

	payload, err := a.store.LoadPayload(s.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Manuscript != "第二章 门\n\n门外有人停下。" {
		t.Fatalf("payload manuscript = %q", payload.Manuscript)
	}
	if s.Editor.Modified() {
		t.Fatal("the buffer still counts as modified after a synchronous save")
	}
}

func TestSaveAsyncWritesTheDirtyNarrativeAndSource(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	s := a.session
	s.Editor.Set("第一章 灯")
	s.SourceEditor.Set("原文开头")
	s.NarrativeDirty = true
	s.NarrativeGraphDirty = true

	s.SaveAsync(a)
	waitFor(t, "the narrative to land", func() bool {
		data, err := a.store.LoadNarrative(s.Project.ID)
		return err == nil && len(data) > 0
	})
	waitFor(t, "the flags to clear", func() bool {
		a.Update(func() {})
		return !s.NarrativeDirty && !s.NarrativeGraphDirty
	})
	source, err := a.store.LoadSource(s.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if source != "原文开头" {
		t.Fatalf("source = %q", source)
	}
	if s.SourceEditor.Modified() {
		t.Fatal("the source buffer still counts as modified")
	}
}

func TestSaveAsyncSkipsTheWriteWhenTheBodyFailed(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	s := a.session
	s.BodyError = "正文页损坏"
	s.Editor.Set("不该写进去的正文")
	s.SaveAsync(a)

	if s.saving {
		t.Fatal("a save started even though the body failed to load")
	}
	payload, err := a.store.LoadPayload(s.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Manuscript == "不该写进去的正文" {
		t.Fatal("the buffer overwrote the manuscript after a body read failure")
	}
}

// A source edit alone has to schedule the one autosave: the translation source is
// written by the same snapshot as the manuscript, so a second timer would only
// give two writers a chance to overwrite each other. The write itself is covered
// by TestSaveAsyncWritesTheDirtyNarrativeAndSource.
func TestEditingTheSourceSchedulesTheOneAutosave(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	s := a.session
	s.SourceEditor.Set("原文改动")
	s.Sync(a)
	if s.saveTimer == nil {
		t.Fatal("a source edit did not schedule the autosave")
	}
}

// A reply being streamed edits no buffer, so the autosave never fires for it. The
// generation checkpoint writes the partial answer, and only once per interval.
func TestGenerationCheckpointsThePartialReply(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	s := a.session
	s.Streaming = true
	s.Payload.Messages = append(s.Payload.Messages, models.NewChatMessage(models.RoleAssistant, "半截回复"))

	s.checkpointDuringGeneration(a)
	waitFor(t, "the partial reply to reach the disk", func() bool {
		payload, err := a.store.LoadPayload(s.Project.ID)
		if err != nil {
			return false
		}
		for _, message := range payload.Messages {
			if message.Content() == "半截回复" {
				return true
			}
		}
		return false
	})

	stamp := s.lastCheckpoint
	s.checkpointDuringGeneration(a)
	if !s.lastCheckpoint.Equal(stamp) {
		t.Fatal("a checkpoint inside the interval saved again")
	}

	s.Streaming = false
	s.checkpointDuringGeneration(a)
	if !s.lastCheckpoint.Equal(stamp) {
		t.Fatal("a checkpoint saved while no generation was running")
	}
}
