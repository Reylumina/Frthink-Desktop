package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoteCoreConfigLoadSave(t *testing.T) {
	root := t.TempDir()

	// Missing file returns zero config without error.
	got, err := LoadRemoteCoreConfig(root)
	if err != nil {
		t.Fatalf("load missing: %v", err)
	}
	if got != (RemoteCoreConfig{}) {
		t.Fatalf("expected zero config, got %+v", got)
	}

	// Save trims trailing slashes and whitespace.
	want := RemoteCoreConfig{
		BaseURL: "  http://192.168.1.20:19888///  ",
		Token:   "  secret-token-value  ",
		Enabled: true,
	}
	if err := SaveRemoteCoreConfig(root, want); err != nil {
		t.Fatalf("save: %v", err)
	}

	// File exists under <root>/pccore-client.json and is separate from settings.json.
	if _, err := os.Stat(filepath.Join(root, "pccore-client.json")); err != nil {
		t.Fatalf("stat pccore-client.json: %v", err)
	}

	got, err = LoadRemoteCoreConfig(root)
	if err != nil {
		t.Fatalf("load saved: %v", err)
	}
	expected := RemoteCoreConfig{
		BaseURL: "http://192.168.1.20:19888",
		Token:   "secret-token-value",
		Enabled: true,
	}
	if got != expected {
		t.Fatalf("got %+v, want %+v", got, expected)
	}

	// Corrupted JSON returns an error.
	if err := os.WriteFile(filepath.Join(root, "pccore-client.json"), []byte("{bad json"), 0o600); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	if _, err := LoadRemoteCoreConfig(root); err == nil {
		t.Fatalf("expected error on corrupt json")
	}
}

func TestRemoteCoreConfigEmptyRoot(t *testing.T) {
	if got, err := LoadRemoteCoreConfig(""); err != nil || got != (RemoteCoreConfig{}) {
		t.Fatalf("empty root load got=%+v err=%v", got, err)
	}
	if err := SaveRemoteCoreConfig("", RemoteCoreConfig{BaseURL: "http://127.0.0.1:19888"}); err == nil {
		t.Fatalf("expected error saving with empty root")
	}
}
