package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"disktracker/internal/theme"
)

// Config holds user-configurable app preferences.
type Config struct {
	ThemeMode theme.Mode `json:"theme_mode"`
}

// ConfigStore persists Config in %LocalAppData%\DiskTracker\config.json.
type ConfigStore struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

// DefaultConfigPath returns %LocalAppData%\DiskTracker\config.json.
func DefaultConfigPath() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "DiskTracker", "config.json"), nil
}

// NewConfigStore loads or initializes ConfigStore at the given path.
func NewConfigStore(path string) (*ConfigStore, error) {
	cs := &ConfigStore{
		path: path,
		cfg:  Config{ThemeMode: theme.ModeAuto},
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cs, nil
		}
		return nil, err
	}
	if len(data) > 0 {
		var loaded Config
		if err := json.Unmarshal(data, &loaded); err == nil {
			switch loaded.ThemeMode {
			case theme.ModeAuto, theme.ModeDark, theme.ModeLight:
				cs.cfg.ThemeMode = loaded.ThemeMode
			default:
				cs.cfg.ThemeMode = theme.ModeAuto
			}
		}
	}
	return cs, nil
}

// ThemeMode returns the currently configured theme mode.
func (c *ConfigStore) ThemeMode() theme.Mode {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cfg.ThemeMode
}

// SetThemeMode updates and atomically persists the theme mode.
func (c *ConfigStore) SetThemeMode(mode theme.Mode) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cfg.ThemeMode = mode
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
