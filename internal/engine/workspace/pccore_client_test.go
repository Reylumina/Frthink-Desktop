package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRemoteCoreConfigLoadSave(t *testing.T) {
	root := t.TempDir()

	// Missing file returns zero config without error.
	got, err := LoadRemoteCoreConfig(root)
	if err != nil {
		t.Fatalf("load missing: %v", err)
	}
	if !reflect.DeepEqual(got, RemoteCoreConfig{}) {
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
	if !reflect.DeepEqual(got, expected) {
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
	if got, err := LoadRemoteCoreConfig(""); err != nil || !reflect.DeepEqual(got, RemoteCoreConfig{}) {
		t.Fatalf("empty root load got=%+v err=%v", got, err)
	}
	if err := SaveRemoteCoreConfig("", RemoteCoreConfig{BaseURL: "http://127.0.0.1:19888"}); err == nil {
		t.Fatalf("expected error saving with empty root")
	}
}

func TestRemoteCoreConfigMultiProfilesAndEffectiveURL(t *testing.T) {
	root := t.TempDir()
	cfg := RemoteCoreConfig{
		BaseURL: "http://legacy.local:19888/",
		Token:   "tok",
		Enabled: true,
		Mode:    "lan",
		LANProfiles: []RemoteCoreProfile{
			{ID: "p1", Name: "家里", BaseURL: " http://192.168.1.10:19888/ ", LauncherURL: "http://192.168.1.10:19889/"},
			{ID: "p2", Name: "工作室", BaseURL: "http://192.168.2.20:19888"},
		},
		ActiveLANProfileID: "p2",
		TailscaleBaseURL:   "http://100.64.0.1:19888/",
		RemoteBaseURL:      "https://relay.example.com/",
		LauncherURL:        "http://fallback-launcher:19889/",
	}
	if err := SaveRemoteCoreConfig(root, cfg); err != nil {
		t.Fatalf("save multi-profile: %v", err)
	}
	got, err := LoadRemoteCoreConfig(root)
	if err != nil {
		t.Fatalf("load multi-profile: %v", err)
	}
	if got.EffectiveBaseURL() != "http://192.168.2.20:19888" {
		t.Fatalf("lan active EffectiveBaseURL = %q", got.EffectiveBaseURL())
	}
	if got.EffectiveLauncherURL() != "http://fallback-launcher:19889" {
		t.Fatalf("lan fallback EffectiveLauncherURL = %q", got.EffectiveLauncherURL())
	}
	got.ActiveLANProfileID = "p1"
	if got.EffectiveLauncherURL() != "http://192.168.1.10:19889" {
		t.Fatalf("lan profile EffectiveLauncherURL = %q", got.EffectiveLauncherURL())
	}
	got.Mode = "tailscale"
	if got.EffectiveBaseURL() != "http://100.64.0.1:19888" {
		t.Fatalf("tailscale EffectiveBaseURL = %q", got.EffectiveBaseURL())
	}
	got.Mode = "remote"
	if got.EffectiveBaseURL() != "https://relay.example.com" {
		t.Fatalf("remote EffectiveBaseURL = %q", got.EffectiveBaseURL())
	}
	// Falls back to legacy BaseURL when mode URL is empty.
	got.RemoteBaseURL = ""
	if got.EffectiveBaseURL() != "http://legacy.local:19888" {
		t.Fatalf("legacy fallback EffectiveBaseURL = %q", got.EffectiveBaseURL())
	}
}
