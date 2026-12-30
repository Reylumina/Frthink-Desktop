package app

import (
	"fmt"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
)

// BenchmarkOpenProject measures the synchronous store work needed to open a book:
// payload, body window, draft journal, source and translations. Headless tests
// run that work inline; a real window owns it on a goroutine.
func BenchmarkOpenProject(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	a := New(workspace.New(st))
	project := models.NewProject("大书")
	payload := models.NewProjectPayload()
	body := strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低。\n", 20000)
	payload.Chapters = []models.Chapter{{ID: models.NewID(), Title: "第一章"}}
	for i := range 400 {
		payload.Messages = append(payload.Messages, models.NewChatMessage(models.RoleAssistant, fmt.Sprintf("第 %d 段回复内容，用于撑起上下文体积。", i)))
	}
	if err := st.SaveProject(project); err != nil {
		b.Fatal(err)
	}
	if err := st.SavePayload(project.ID, payload); err != nil {
		b.Fatal(err)
	}
	if err := st.SaveBody(project.ID, body, payload.Chapters); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		a.shelf.loadProject(project)
	}
}

// BenchmarkRequestMessages measures the prompt assembly that runs on the UI thread
// when the author presses send. A "preparing" phase with a cancel button could move
// this work off the send path, so the benchmark decides whether the desktop needs
// one.
func BenchmarkRequestMessages(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	a := New(workspace.New(st))
	a.NewProject("大书")
	s := a.session
	body := strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低，听见门外有人停下。\n", 16000)
	s.Body.Set(body)
	for i := range 60 {
		s.Payload.Messages = append(s.Payload.Messages, models.NewChatMessage(models.RoleUser, fmt.Sprintf("第 %d 个问题，接着写。", i)))
		s.Payload.Messages = append(s.Payload.Messages, models.NewChatMessage(models.RoleAssistant, strings.Repeat("回答内容。", 40)))
	}
	history := s.Payload.Messages
	b.ResetTimer()
	for b.Loop() {
		if messages := s.requestMessagesWithBudget(a, history, runtime.Budget{}); len(messages) == 0 {
			b.Fatal("empty prompt")
		}
	}
}

// BenchmarkFirstSendAfterOpen measures the assembly that runs when the author
// presses send on a freshly opened book. The background warm-up should leave this
// near the steady-state cost instead of the cold scan measured above.
func BenchmarkFirstSendAfterOpen(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	a := New(workspace.New(st))
	a.NewProject("大书")
	s := a.session
	s.Body.Set(strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低，听见门外有人停下。\n", 16000))
	for i := range 60 {
		s.Payload.Messages = append(s.Payload.Messages, models.NewChatMessage(models.RoleUser, fmt.Sprintf("第 %d 个问题，接着写。", i)))
		s.Payload.Messages = append(s.Payload.Messages, models.NewChatMessage(models.RoleAssistant, strings.Repeat("回答内容。", 40)))
	}
	a.SaveAll()
	project := s.Project
	b.ResetTimer()
	for b.Loop() {
		b.StopTimer()
		a.shelf.loadProject(project)
		history := a.session.Payload.Messages
		b.StartTimer()
		if messages := a.session.requestMessagesWithBudget(a, history, runtime.Budget{}); len(messages) == 0 {
			b.Fatal("empty prompt")
		}
	}
}
