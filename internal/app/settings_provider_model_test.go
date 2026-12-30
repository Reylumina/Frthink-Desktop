package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// openModelField clicks the model field at its end, as reaching for the end of
// a name does, which opens the list.
func openModelField(t *testing.T, tt *ui.Tester) {
	t.Helper()
	label, ok := tt.Find("模型")
	if !ok {
		t.Fatalf("no model label: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: label.X + label.W - 24, Y: label.Y + label.H + Space1 + ControlHeightComfort/2})
	tt.Frame()
}

// The model row is one combobox: the fetched names hang off the field itself,
// so a click opens them and a choice writes the field. There is no second
// "available models" row underneath.
func TestModelFieldOffersFetchedModels(t *testing.T) {
	a := newTestApp(t)
	provider := &a.settings.Providers[a.providerCtrl.settingsProvider]
	provider.Model = "model-one"
	a.providerCtrl.chatModelOptions = map[string][]string{provider.ID: {"model-one", "model-two", "other-three"}}
	a.providerCtrl.chatModelBusy = map[string]bool{}
	a.providerCtrl.chatModelErr = map[string]string{}

	tt := ui.NewTester(a.View, 1280, 900)
	a.router.Replace("/settings")
	settlePage(tt)

	if tt.HasText("可用模型列表") {
		t.Fatalf("the model list still has its own row: %q", tt.Texts())
	}
	openModelField(t, tt)
	if !tt.HasText("model-two") || !tt.HasText("other-three") {
		t.Fatalf("the field shows no options: %q", tt.Texts())
	}
	if err := tt.Click("model-two"); err != nil {
		t.Fatalf("choose a model: %v", err)
	}
	tt.Frame()
	if got := a.settings.Providers[a.providerCtrl.settingsProvider].Model; got != "model-two" {
		t.Fatalf("model = %q, want model-two", got)
	}
}

// Typing in the field filters the options past the name it opened with, so a
// provider's hundred fetched names narrow to the one the author is after.
func TestModelFieldFiltersItsOptions(t *testing.T) {
	a := newTestApp(t)
	provider := &a.settings.Providers[a.providerCtrl.settingsProvider]
	provider.Model = "model-one"
	list := make([]string, 0, 41)
	for i := range 40 {
		list = append(list, fmt.Sprintf("gemini-%02d", i))
	}
	list = append(list, "deepseek-chat")
	a.providerCtrl.chatModelOptions = map[string][]string{provider.ID: list}
	a.providerCtrl.chatModelBusy = map[string]bool{}
	a.providerCtrl.chatModelErr = map[string]string{}

	tt := ui.NewTester(a.View, 1280, 900)
	a.router.Replace("/settings")
	settlePage(tt)

	openModelField(t, tt)
	tt.Type("deep")
	tt.Frame()
	if !tt.HasText("deepseek-chat") || tt.HasText("gemini-01") {
		t.Fatalf("typing did not filter the options: %q", tt.Texts())
	}
	if err := tt.Click("deepseek-chat"); err != nil {
		t.Fatalf("choose the filtered model: %v", err)
	}
	tt.Frame()
	if got := a.settings.Providers[a.providerCtrl.settingsProvider].Model; got != "deepseek-chat" {
		t.Fatalf("model = %q, want deepseek-chat", got)
	}
}
