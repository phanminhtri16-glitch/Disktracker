package storage

import (
	"path/filepath"
	"testing"

	"disktracker/internal/theme"
)

func TestConfigStoreThemePersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "DiskTracker", "config.json")
	cs, err := NewConfigStore(path)
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}
	if cs.ThemeMode() != theme.ModeAuto {
		t.Fatalf("expected default ModeAuto, got %s", cs.ThemeMode())
	}

	if err := cs.SetThemeMode(theme.ModeDark); err != nil {
		t.Fatalf("SetThemeMode failed: %v", err)
	}

	reloaded, err := NewConfigStore(path)
	if err != nil {
		t.Fatalf("reopen NewConfigStore failed: %v", err)
	}
	if reloaded.ThemeMode() != theme.ModeDark {
		t.Fatalf("expected persisted ModeDark, got %s", reloaded.ThemeMode())
	}
}
