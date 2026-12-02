package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// On a wide window the manuscript sits beside the conversation, because reading
// what came before while writing what comes next is the task. On a narrow one
// there is no room, and the column would squeeze the prose it is meant to serve.
func TestTheManuscriptSitsBesideTheConversationWhenTheWindowIsWide(t *testing.T) {
	a := newTestApp(t)
	wide := ui.NewTester(a.View, 1600, 900)
	newBook(t, wide)
	a.session.Editor.Set("三阳交泰产群生，仙石胞含日月精。\n\n借卵化猴完大道，假他名姓配丹成。")
	wide.Frame()

	if err := wide.Click("打开"); err != nil {
		t.Fatalf("a 1600 pt window has no manuscript column: %v", err)
	}

	b := newTestApp(t)
	narrow := ui.NewTester(b.View, 900, 760)
	newBook(t, narrow)
	narrow.Frame()
	if err := narrow.Click("打开"); err == nil {
		t.Fatal("a 900 pt window kept the manuscript column")
	}
}
