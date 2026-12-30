package app

import (
	"fmt"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
)

// BenchmarkSaveNow measures the synchronous save the close path and the save button use.
// Autosave runs on a goroutine, but this one blocks the UI thread by design, so the
// number says how long closing a book can freeze the window.
func BenchmarkSaveNow(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	a := New(workspace.New(st))
	project, err := st.CreateProject("保存")
	if err != nil {
		b.Fatal(err)
	}
	payload, err := st.LoadPayload(project.ID)
	if err != nil {
		b.Fatal(err)
	}
	for i := range 400 {
		payload.Messages = append(payload.Messages, models.NewChatMessage(models.RoleAssistant,
			fmt.Sprintf("第 %d 段回复，用来撑起一次保存要序列化的上下文体积。", i)))
	}
	if err := st.SavePayload(project.ID, payload); err != nil {
		b.Fatal(err)
	}
	a.shelf.loadProject(project)
	s := a.session
	body := strings.Repeat("雨落在某城的铁皮屋顶上，某人把灯芯压低。\n", 4000)
	s.Body.Set(body)
	b.ResetTimer()
	i := 0
	for b.Loop() {
		s.Body.Set(fmt.Sprintf("%s第 %d 次修改。", body, i))
		s.SaveNow(a)
		i++
	}
}
