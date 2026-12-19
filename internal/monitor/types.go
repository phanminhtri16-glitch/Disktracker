package monitor

import "time"

// ThresholdBytes is 500 MiB in bytes (524,288,000), matching Windows Explorer's MB unit.
const ThresholdBytes int64 = 500 * 1024 * 1024

const (
	DirectionIncrease = "increase"
	DirectionDecrease = "decrease"

	ActionCreated  = "created"
	ActionModified = "modified"
	ActionDeleted  = "deleted"
)

// FolderDelta represents the net byte change attributed to a folder during a cycle.
// Positive DeltaBytes means disk space was consumed; negative means space was freed.
type FolderDelta struct {
	Path       string `json:"path"`
	DeltaBytes int64  `json:"delta_bytes"`
}

// FileChange records an individual file creation, modification, or deletion within a cycle.
type FileChange struct {
	Path       string `json:"path"`
	Action     string `json:"action"`
	DeltaBytes int64  `json:"delta_bytes"`
}

// FluctuationEvent records a single >= 500 MiB disk usage change on drive C:.
type FluctuationEvent struct {
	ID             string        `json:"id"`
	Timestamp      time.Time     `json:"timestamp"`
	Direction      string        `json:"direction"`
	DeltaBytes     int64         `json:"delta_bytes"`
	FreeAfterBytes uint64        `json:"free_after_bytes"`
	TotalBytes     uint64        `json:"total_bytes"`
	PrimaryFolder  string        `json:"primary_folder"`
	CauseSummary   string        `json:"cause_summary"`
	TopFolders     []FolderDelta `json:"top_folders,omitempty"`
	TopFiles       []FileChange  `json:"top_files,omitempty"`
}

// DiskSnapshot holds the live drive C: state and current cycle accumulation.
type DiskSnapshot struct {
	TotalBytes      uint64
	FreeBytes       uint64
	UsedBytes       uint64
	CycleDeltaBytes int64
	Paused          bool
}
