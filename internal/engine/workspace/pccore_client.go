package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"frthink/internal/core/store"
)

const remoteCoreConfigFile = "pccore-client.json"

// RemoteCoreProfile stores one named LAN endpoint for a paired remote PC Core.
type RemoteCoreProfile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	BaseURL     string `json:"baseUrl"`
	LauncherURL string `json:"launcherUrl,omitempty"`
}

// RemoteCoreConfig persists machine-local remote PC Core pairing settings in
// <root>/pccore-client.json, separate from synced settings.json.
type RemoteCoreConfig struct {
	BaseURL            string              `json:"base_url,omitzero"`
	Token              string              `json:"token,omitzero"`
	Enabled            bool                `json:"enabled,omitzero"`
	Mode               string              `json:"mode,omitempty"`
	LANProfiles        []RemoteCoreProfile `json:"lanProfiles,omitempty"`
	ActiveLANProfileID string              `json:"activeLanProfileId,omitempty"`
	TailscaleBaseURL   string              `json:"tailscaleBaseUrl,omitempty"`
	RemoteBaseURL      string              `json:"remoteBaseUrl,omitempty"`
	LauncherURL        string              `json:"launcherUrl,omitempty"`
}

// EffectiveMode returns the active connection mode ("lan", "tailscale", or "remote").
func (c RemoteCoreConfig) EffectiveMode() string {
	switch strings.ToLower(strings.TrimSpace(c.Mode)) {
	case "tailscale":
		return "tailscale"
	case "remote":
		return "remote"
	default:
		return "lan"
	}
}

// EffectiveBaseURL returns the base URL for the active mode/profile, falling
// back to the legacy BaseURL field when no mode-specific URL is configured.
func (c RemoteCoreConfig) EffectiveBaseURL() string {
	c = c.Normalized()
	switch c.EffectiveMode() {
	case "tailscale":
		if c.TailscaleBaseURL != "" {
			return c.TailscaleBaseURL
		}
	case "remote":
		if c.RemoteBaseURL != "" {
			return c.RemoteBaseURL
		}
	default:
		return c.lanBaseURL()
	}
	return c.BaseURL
}

func (c RemoteCoreConfig) lanBaseURL() string {
	if c.ActiveLANProfileID != "" {
		for _, profile := range c.LANProfiles {
			if profile.ID == c.ActiveLANProfileID && profile.BaseURL != "" {
				return profile.BaseURL
			}
		}
	}
	if c.BaseURL != "" {
		return c.BaseURL
	}
	for _, profile := range c.LANProfiles {
		if profile.BaseURL != "" {
			return profile.BaseURL
		}
	}
	return ""
}

// EffectiveLauncherURL returns the launcher health URL for the active mode/profile.
func (c RemoteCoreConfig) EffectiveLauncherURL() string {
	c = c.Normalized()
	if c.EffectiveMode() == "lan" && c.ActiveLANProfileID != "" {
		for _, p := range c.LANProfiles {
			if p.ID == c.ActiveLANProfileID && p.LauncherURL != "" {
				return p.LauncherURL
			}
		}
	}
	return c.LauncherURL
}

// Normalized returns a trimmed copy of c with trailing slashes removed from URLs.
func (c RemoteCoreConfig) Normalized() RemoteCoreConfig {
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	c.Token = strings.TrimSpace(c.Token)
	c.Mode = strings.ToLower(strings.TrimSpace(c.Mode))
	switch c.Mode {
	case "", "lan", "tailscale", "remote":
	default:
		c.Mode = "lan"
	}
	c.ActiveLANProfileID = strings.TrimSpace(c.ActiveLANProfileID)
	c.TailscaleBaseURL = strings.TrimRight(strings.TrimSpace(c.TailscaleBaseURL), "/")
	c.RemoteBaseURL = strings.TrimRight(strings.TrimSpace(c.RemoteBaseURL), "/")
	c.LauncherURL = strings.TrimRight(strings.TrimSpace(c.LauncherURL), "/")
	if len(c.LANProfiles) > 0 {
		profiles := make([]RemoteCoreProfile, len(c.LANProfiles))
		for i, p := range c.LANProfiles {
			profiles[i] = RemoteCoreProfile{
				ID:          strings.TrimSpace(p.ID),
				Name:        strings.TrimSpace(p.Name),
				BaseURL:     strings.TrimRight(strings.TrimSpace(p.BaseURL), "/"),
				LauncherURL: strings.TrimRight(strings.TrimSpace(p.LauncherURL), "/"),
			}
		}
		c.LANProfiles = profiles
	}
	return c
}

// LoadRemoteCoreConfig reads <root>/pccore-client.json. Missing files return
// a zero RemoteCoreConfig and nil error.
func LoadRemoteCoreConfig(root string) (RemoteCoreConfig, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return RemoteCoreConfig{}, nil
	}
	path := filepath.Join(root, remoteCoreConfigFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return RemoteCoreConfig{}, nil
		}
		return RemoteCoreConfig{}, err
	}
	var cfg RemoteCoreConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return RemoteCoreConfig{}, err
	}
	return cfg.Normalized(), nil
}

// SaveRemoteCoreConfig writes cfg atomically to <root>/pccore-client.json.
func SaveRemoteCoreConfig(root string, cfg RemoteCoreConfig) error {
	root = strings.TrimSpace(root)
	if root == "" {
		return fmt.Errorf("workspace root is empty")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg.Normalized(), "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	path := filepath.Join(root, remoteCoreConfigFile)
	return store.WriteFileAtomic(path, func(w io.Writer) error {
		_, err := w.Write(raw)
		return err
	})
}

// LoadRemoteCoreConfig reads the machine-local remote PC Core config from the workspace root.
func (s *Service) LoadRemoteCoreConfig() (RemoteCoreConfig, error) {
	if s == nil || s.store == nil {
		return RemoteCoreConfig{}, fmt.Errorf("workspace store is not initialized")
	}
	return LoadRemoteCoreConfig(s.store.Root)
}

// SaveRemoteCoreConfig persists the machine-local remote PC Core config under the workspace root.
func (s *Service) SaveRemoteCoreConfig(cfg RemoteCoreConfig) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return SaveRemoteCoreConfig(s.store.Root, cfg)
}
