package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"disktracker/internal/monitor"
)

// MaxLogs caps the persisted >= 1 GiB log history to keep storage and RAM tiny.
const MaxLogs = 200

// Store persists >= 1 GiB fluctuation events to a compact JSON file.
type Store struct {
	mu     sync.RWMutex
	path   string
	events []monitor.FluctuationEvent
}

// DefaultPath returns %LocalAppData%\DiskTracker\logs.json.
func DefaultPath() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "DiskTracker", "logs.json"), nil
}

// NewStore opens or initializes a Store at the given file path.
func NewStore(path string) (*Store, error) {
	s := &Store{
		path:   path,
		events: make([]monitor.FluctuationEvent, 0),
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(data) > 0 {
		var loaded []monitor.FluctuationEvent
		if err := json.Unmarshal(data, &loaded); err == nil {
			if len(loaded) > MaxLogs {
				loaded = loaded[:MaxLogs]
			}
			s.events = loaded
		}
	}
	return s, nil
}

// Dir returns the directory containing logs.json and ensures it exists.
func (s *Store) Dir() string {
	dir := filepath.Dir(s.path)
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

// Add prepends a new event, enforces MaxLogs, and persists atomically.
func (s *Store) Add(ev monitor.FluctuationEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	updated := make([]monitor.FluctuationEvent, 0, len(s.events)+1)
	updated = append(updated, ev)
	updated = append(updated, s.events...)
	if len(updated) > MaxLogs {
		updated = updated[:MaxLogs]
	}
	s.events = updated
	return s.saveLocked()
}

// List returns a copy of stored events (newest first).
func (s *Store) List() []monitor.FluctuationEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]monitor.FluctuationEvent, len(s.events))
	copy(out, s.events)
	return out
}

// Reload re-reads persisted events from disk.
func (s *Store) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.events = make([]monitor.FluctuationEvent, 0)
			return nil
		}
		return err
	}
	if len(data) == 0 {
		s.events = make([]monitor.FluctuationEvent, 0)
		return nil
	}
	var loaded []monitor.FluctuationEvent
	if err := json.Unmarshal(data, &loaded); err != nil {
		return err
	}
	if len(loaded) > MaxLogs {
		loaded = loaded[:MaxLogs]
	}
	s.events = loaded
	return nil
}

// Clear removes all persisted logs.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.events = make([]monitor.FluctuationEvent, 0)
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.events, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
