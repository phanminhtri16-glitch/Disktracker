package monitor

import (
	"fmt"
	"testing"
	"time"
)

func TestTrackerThresholdBothDirections(t *testing.T) {
	tr := NewTracker()
	const oneGiB uint64 = 1024 * 1024 * 1024
	const total uint64 = 500 * oneGiB
	const startFree uint64 = 200 * oneGiB

	// Pre-existing file observed before baseline, then removed in cycle 2.
	tr.ObserveFileSize(`C:\Users\ADMIN\Videos\movie.mkv`, 700*1024*1024)

	// Baseline sample should not emit an event.
	if ev := tr.EvaluateDiskSample(total, startFree, time.Now()); ev != nil {
		t.Fatalf("expected nil on baseline sample")
	}

	// Small fluctuation (< 500 MiB) should not emit an event.
	tr.ObserveFileSize(`C:\Users\ADMIN\Downloads\small.zip`, 300*1024*1024)
	if ev := tr.EvaluateDiskSample(total, startFree-300*1024*1024, time.Now()); ev != nil {
		t.Fatalf("expected nil for < 500 MiB fluctuation")
	}

	// Crossing >= 500 MiB consumed should emit DirectionIncrease with folder attribution.
	tr.ObserveFileSize(`C:\Users\ADMIN\Downloads\big.iso`, 300*1024*1024)
	ev := tr.EvaluateDiskSample(total, startFree-uint64(ThresholdBytes+100*1024*1024), time.Now())
	if ev == nil {
		t.Fatalf("expected event when >= 500 MiB consumed")
	}
	if ev.Direction != DirectionIncrease {
		t.Fatalf("expected DirectionIncrease, got %s", ev.Direction)
	}
	if ev.PrimaryFolder != `C:\Users\ADMIN\Downloads` {
		t.Fatalf("expected Downloads folder attribution, got %s", ev.PrimaryFolder)
	}
	if len(ev.TopFiles) == 0 || ev.TopFiles[0].Action != ActionCreated {
		t.Fatalf("expected created TopFiles entry, got %+v", ev.TopFiles)
	}

	// Cycle reset: deleting the 700 MiB file should emit DirectionDecrease.
	afterIncreaseFree := startFree - uint64(ThresholdBytes+100*1024*1024)
	tr.ObserveFileRemoved(`C:\Users\ADMIN\Videos\movie.mkv`)
	ev2 := tr.EvaluateDiskSample(total, afterIncreaseFree+uint64(ThresholdBytes+200*1024*1024), time.Now())
	if ev2 == nil {
		t.Fatalf("expected event when >= 500 MiB freed")
	}
	if ev2.Direction != DirectionDecrease {
		t.Fatalf("expected DirectionDecrease, got %s", ev2.Direction)
	}
	if ev2.PrimaryFolder != `C:\Users\ADMIN\Videos` {
		t.Fatalf("expected Videos folder attribution, got %s", ev2.PrimaryFolder)
	}
	if len(ev2.TopFiles) == 0 || ev2.TopFiles[0].Action != ActionDeleted {
		t.Fatalf("expected deleted TopFiles entry, got %+v", ev2.TopFiles)
	}
}

func TestTrackerPrunesMinorFolders(t *testing.T) {
	tr := NewTracker()
	for i := 0; i < maxTrackedFolders+120; i++ {
		path := fmt.Sprintf(`C:\Temp\dir%d\file.tmp`, i)
		tr.ObserveFileSize(path, 1024) // 1 KB (< pruneMinBytes)
	}

	tr.mu.Lock()
	count := len(tr.folderDeltas)
	tr.mu.Unlock()

	if count > maxTrackedFolders {
		t.Fatalf("expected folderDeltas to be pruned <= %d, got %d", maxTrackedFolders, count)
	}
}

func TestNormalizeFolder(t *testing.T) {
	got := NormalizeFolder(`C:\Users\ADMIN\Downloads\Sub\archive.zip`)
	want := `C:\Users\ADMIN\Downloads`
	if got != want {
		t.Fatalf("NormalizeFolder = %q, want %q", got, want)
	}
}
