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

// RemoteCoreConfig persists machine-local remote PC Core pairing settings in
// <root>/pccore-client.json, separate from synced settings.json.
type RemoteCoreConfig struct {
	BaseURL string `json:"base_url,omitzero"`
	Token   string `json:"token,omitzero"`
	Enabled bool   `json:"enabled,omitzero"`
}

// Normalized returns a trimmed copy of c with trailing slashes removed from BaseURL.
func (c RemoteCoreConfig) Normalized() RemoteCoreConfig {
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	c.Token = strings.TrimSpace(c.Token)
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
