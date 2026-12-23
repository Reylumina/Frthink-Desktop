package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// TestWriterKeepsTheComposerInsideTheWindow covers the writer at the window
// heights the desktop runs at, including the 840 DIP a 1680x1120 window has at
// 200% scaling. The conversation and the composer share one column, and the
// composer is fixed at the bottom: a split sized to the whole page rather than
// to the room under the header pushed the send row past the window edge, and
// only a short window showed it.
func TestWriterKeepsTheComposerInsideTheWindow(t *testing.T) {
	sizes := []struct {
		name string
		w, h int
	}{
		{"1260x840", 1260, 840},
		{"1024x700", 1024, 700},
		{"1440x900", 1440, 900},
		{"1920x1080", 1920, 1080},
		{"900x620", 900, 620},
	}
	for _, size := range sizes {
		t.Run(size.name, func(t *testing.T) {
			a := newTestApp(t)
			tt := ui.NewTester(a.View, float32(size.w), float32(size.h))
			newBook(t, tt)
			tt.Frame()
			seedWriterTranscript(a)
			tt.Frame()

			send, ok := tt.AccessByRole(ui.RoleButton, "发送")
			if !ok {
				t.Fatal("the composer has no send button")
			}
			if send.Bounds.W == 0 || send.Bounds.H == 0 {
				t.Fatalf("the send button is outside the window: %v", send.Bounds)
			}
			if send.Bounds.Y+send.Bounds.H > float32(size.h) {
				t.Fatalf("the send button ends at %v, past the %v DIP window", send.Bounds.Y+send.Bounds.H, float32(size.h))
			}
			edit := composerField(t, tt)
			if edit.Bounds.Y+edit.Bounds.H > float32(size.h) {
				t.Fatalf("the composer ends at %v, past the %v DIP window", edit.Bounds.Y+edit.Bounds.H, float32(size.h))
			}
			if edit.Bounds.H < 40 {
				t.Fatalf("the composer is %v DIP tall, too short for two lines", edit.Bounds.H)
			}
			model, ok := tt.AccessByRole(ui.RoleButton, "模型与思考")
			if !ok || model.Bounds.H == 0 {
				t.Fatalf("the model control is not visible: %v", model.Bounds)
			}
			if model.Bounds.Y+model.Bounds.H > float32(size.h) {
				t.Fatalf("the model control ends at %v, past the %v DIP window", model.Bounds.Y+model.Bounds.H, float32(size.h))
			}
		})
	}
}

// composerField finds the composer's text area, which carries the composer's
// placeholder rather than a label.
func composerField(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Placeholder == "告诉码字机你的创作想法…" {
			return info
		}
	}
	t.Fatal("the composer has no text field")
	return ui.AccessInfo{}
}

// seedWriterTranscript fills the conversation until it is taller than the
// window, so the list scrolls and the composer is what the flex layout has to
// reserve room for.
func seedWriterTranscript(a *App) {
	a.session.setDraft("让配角甲不要直接说出盒子的来历。")
	a.session.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "这段雨夜有点吵，压住声音，只留灯和钥匙。"),
		models.NewChatMessage(models.RoleAssistant, "雨声退到屋檐外。\n\n某人把灯芯压低，门外的脚步停了一息，又远了。"),
		models.NewChatMessage(models.RoleUser, "天没亮，某人把铜盒揣在怀里去了桥头。\n\n配角甲蹲在石阶上，看水。潮还没退尽，水面上浮着几根烂草，慢慢往桥洞里钻。\n\n“盒子是你的。”某人把铜盒放在他脚边。\n\n“我捞上来的。”\n\n“我问的是谁沉下去的。”\n\n配角甲把手里一片碎瓦丢进水里。水面开个口子，又合上。\n\n“退潮的时候，”他说，“桥下会多出一条路。走的人不多。”\n\n某人没接话。\n\n“你父亲走过几回。”配角甲站起来，膝盖响了一声，“几回，我没数。”"),
		models.NewChatMessage(models.RoleAssistant, "雾从桥洞那头漫过来，凉得贴在脸上。\n\n某人把铜盒收回怀里，指头碰到盒盖上的划痕，停住了。\n\n配角甲低头看自己的鞋。鞋面上全是泥。\n\n“你回去看锁。”他说，“哪一把锁孔里是干的，哪一把是湿的。”"),
	}
	a.session.Sync(a)
}
