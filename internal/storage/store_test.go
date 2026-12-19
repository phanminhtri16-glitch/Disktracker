package storage

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"disktracker/internal/monitor"
)

func TestStoreAddListCapAndClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "DiskTracker", "logs.json")
	s, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if len(s.List()) != 0 {
		t.Fatalf("expected empty store initially")
	}

	for i := 0; i < MaxLogs+15; i++ {
		err := s.Add(monitor.FluctuationEvent{
			ID:            fmt.Sprintf("ev-%d", i),
			Timestamp:     time.Now().UTC(),
			Direction:     monitor.DirectionIncrease,
			DeltaBytes:    monitor.ThresholdBytes,
			PrimaryFolder: `C:\Users\ADMIN\Downloads`,
			CauseSummary:  "Files created or modified",
		})
		if err != nil {
			t.Fatalf("Add failed at %d: %v", i, err)
		}
	}

	list := s.List()
	if len(list) != MaxLogs {
		t.Fatalf("expected %d logs, got %d", MaxLogs, len(list))
	}
	if list[0].ID != fmt.Sprintf("ev-%d", MaxLogs+14) {
		t.Fatalf("expected newest log first, got %s", list[0].ID)
	}

	// Re-open from disk to verify persistence.
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatalf("reopen NewStore failed: %v", err)
	}
	if len(reloaded.List()) != MaxLogs {
		t.Fatalf("expected %d persisted logs, got %d", MaxLogs, len(reloaded.List()))
	}

	if err := reloaded.Clear(); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	if len(reloaded.List()) != 0 {
		t.Fatalf("expected 0 logs after Clear")
	}
}
