package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// BenchmarkOpenProject measures how long the shelf freezes when a book is opened,
// because loadProject still reads the payload, the body, the source and the
// narrative on the UI thread. The number is the argument for moving those reads
// to a goroutine, so it is recorded rather than guessed.
func BenchmarkOpenProject(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	a := New(st)
	project := models.NewProject("大书")
	payload := models.NewProjectPayload()
	body := strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低。\n", 20000)
	payload.Chapters = []models.Chapter{{ID: models.NewID(), Title: "第一章"}}
	for i := 0; i < 400; i++ {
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
	for i := 0; i < b.N; i++ {
		a.loadProject(project)
	}
}

// BenchmarkRequestMessages measures the prompt assembly that runs on the UI thread
// when the author presses send. iOS runs this in a "preparing" phase with its own
// cancel button, so the number decides whether the desktop needs the same.
func BenchmarkRequestMessages(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	a := New(st)
	a.NewProject("大书")
	s := a.session
	body := strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低，听见门外有人停下。\n", 16000)
	s.Editor.Set(body)
	for i := 0; i < 60; i++ {
		s.Payload.Messages = append(s.Payload.Messages, models.NewChatMessage(models.RoleUser, fmt.Sprintf("第 %d 个问题，接着写。", i)))
		s.Payload.Messages = append(s.Payload.Messages, models.NewChatMessage(models.RoleAssistant, strings.Repeat("回答内容。", 40)))
	}
	history := s.Payload.Messages
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if messages := s.requestMessagesFor(a, history); len(messages) == 0 {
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
	a := New(st)
	a.NewProject("大书")
	s := a.session
	s.Editor.Set(strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低，听见门外有人停下。\n", 16000))
	for i := 0; i < 60; i++ {
		s.Payload.Messages = append(s.Payload.Messages, models.NewChatMessage(models.RoleUser, fmt.Sprintf("第 %d 个问题，接着写。", i)))
		s.Payload.Messages = append(s.Payload.Messages, models.NewChatMessage(models.RoleAssistant, strings.Repeat("回答内容。", 40)))
	}
	a.SaveAll()
	project := s.Project
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		a.loadProject(project)
		deadline := time.Now().Add(10 * time.Second)
		for a.session.AnchorCacheKey == "" && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		history := a.session.Payload.Messages
		b.StartTimer()
		if messages := a.session.requestMessagesFor(a, history); len(messages) == 0 {
			b.Fatal("empty prompt")
		}
	}
}
