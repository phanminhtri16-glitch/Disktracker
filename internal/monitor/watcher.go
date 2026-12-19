package monitor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	maxTrackedFolders = 250
	maxTrackedFiles   = 400
	maxCachedFiles    = 1500
	maxTopFiles       = 20
	pruneMinBytes     = 1024 * 1024      // 1 MiB
	filePruneMinBytes = 512 * 1024       // 512 KiB
	attribMinBytes    = 64 * 1024 * 1024 // 64 MiB
	readBufSize       = 64 * 1024
	pollInterval      = 2 * time.Second
)

// Tracker maintains the current C:\ cycle baseline and bounded folder/file deltas.
type Tracker struct {
	mu           sync.Mutex
	hasBaseline  bool
	baselineFree uint64
	lastTotal    uint64
	lastFree     uint64
	paused       bool

	folderDeltas map[string]int64
	fileDeltas   map[string]FileChange
	fileSizes    map[string]int64
}

// NewTracker creates a fresh cycle tracker.
func NewTracker() *Tracker {
	return &Tracker{
		folderDeltas: make(map[string]int64, 64),
		fileDeltas:   make(map[string]FileChange, 64),
		fileSizes:    make(map[string]int64, 256),
	}
}

// SetPaused pauses or resumes cycle accumulation.
func (t *Tracker) SetPaused(paused bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.paused = paused
}

// IsPaused returns whether monitoring is paused.
func (t *Tracker) IsPaused() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.paused
}

// Snapshot returns the current drive state and cycle delta.
func (t *Tracker) Snapshot() DiskSnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()

	var used uint64
	if t.lastTotal >= t.lastFree {
		used = t.lastTotal - t.lastFree
	}
	var cycleDelta int64
	if t.hasBaseline {
		cycleDelta = int64(t.baselineFree) - int64(t.lastFree)
	}
	return DiskSnapshot{
		TotalBytes:      t.lastTotal,
		FreeBytes:       t.lastFree,
		UsedBytes:       used,
		CycleDeltaBytes: cycleDelta,
		Paused:          t.paused,
	}
}

// ObserveFileSize records a created or modified file's current size.
func (t *Tracker) ObserveFileSize(fullPath string, newSize int64) {
	t.ObserveFileChange(fullPath, newSize, false)
}

// ObserveFileChange records a created or modified file's current size and action.
func (t *Tracker) ObserveFileChange(fullPath string, newSize int64, isNew bool) {
	if newSize < 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.paused {
		return
	}

	prevSize, exists := t.fileSizes[fullPath]
	var delta int64
	if exists {
		delta = newSize - prevSize
	} else {
		delta = newSize
	}

	if len(t.fileSizes) >= maxCachedFiles && !exists {
		t.evictFileCacheLocked()
	}
	t.fileSizes[fullPath] = newSize

	if delta != 0 {
		t.addFolderDeltaLocked(NormalizeFolder(fullPath), delta)
		action := ActionModified
		if isNew || !exists {
			action = ActionCreated
		}
		t.recordFileDeltaLocked(fullPath, action, delta)
	}
}

// ObserveFileRemoved records a deleted or moved-away file using its cached size.
func (t *Tracker) ObserveFileRemoved(fullPath string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.paused {
		return
	}

	prevSize, exists := t.fileSizes[fullPath]
	delete(t.fileSizes, fullPath)
	if !exists || prevSize <= 0 {
		if len(t.fileDeltas) < maxTrackedFiles/4 {
			t.recordFileDeltaLocked(fullPath, ActionDeleted, 0)
		}
		return
	}
	t.addFolderDeltaLocked(NormalizeFolder(fullPath), -prevSize)
	t.recordFileDeltaLocked(fullPath, ActionDeleted, -prevSize)
}

func (t *Tracker) recordFileDeltaLocked(fullPath, action string, delta int64) {
	if fullPath == "" {
		return
	}
	cur, ok := t.fileDeltas[fullPath]
	if ok {
		cur.DeltaBytes += delta
		// Preserve "created" if created and expanded within the same cycle, unless deleted.
		if action == ActionDeleted || cur.Action != ActionCreated {
			cur.Action = action
		}
		if cur.DeltaBytes == 0 && action != ActionDeleted {
			delete(t.fileDeltas, fullPath)
			return
		}
		t.fileDeltas[fullPath] = cur
	} else {
		t.fileDeltas[fullPath] = FileChange{
			Path:       fullPath,
			Action:     action,
			DeltaBytes: delta,
		}
	}
	if len(t.fileDeltas) > maxTrackedFiles {
		t.pruneMinorFilesLocked()
	}
}

func (t *Tracker) pruneMinorFilesLocked() {
	for k, v := range t.fileDeltas {
		if abs64(v.DeltaBytes) < filePruneMinBytes {
			delete(t.fileDeltas, k)
		}
	}
	if len(t.fileDeltas) > maxTrackedFiles {
		items := make([]FileChange, 0, len(t.fileDeltas))
		for _, v := range t.fileDeltas {
			items = append(items, v)
		}
		sort.Slice(items, func(i, j int) bool {
			return abs64(items[i].DeltaBytes) > abs64(items[j].DeltaBytes)
		})
		trimmed := make(map[string]FileChange, maxTrackedFiles/2)
		limit := maxTrackedFiles / 2
		if limit > len(items) {
			limit = len(items)
		}
		for i := 0; i < limit; i++ {
			trimmed[items[i].Path] = items[i]
		}
		t.fileDeltas = trimmed
	}
}

func (t *Tracker) addFolderDeltaLocked(folder string, delta int64) {
	if folder == "" {
		return
	}
	t.folderDeltas[folder] += delta
	if t.folderDeltas[folder] == 0 {
		delete(t.folderDeltas, folder)
	}
	if len(t.folderDeltas) > maxTrackedFolders {
		t.pruneMinorFoldersLocked()
	}
}

func (t *Tracker) pruneMinorFoldersLocked() {
	for k, v := range t.folderDeltas {
		if abs64(v) < pruneMinBytes {
			delete(t.folderDeltas, k)
		}
	}
	// If still above cap, keep only the largest entries.
	if len(t.folderDeltas) > maxTrackedFolders {
		items := make([]FolderDelta, 0, len(t.folderDeltas))
		for k, v := range t.folderDeltas {
			items = append(items, FolderDelta{Path: k, DeltaBytes: v})
		}
		sort.Slice(items, func(i, j int) bool {
			return abs64(items[i].DeltaBytes) > abs64(items[j].DeltaBytes)
		})
		trimmed := make(map[string]int64, maxTrackedFolders/2)
		limit := maxTrackedFolders / 2
		if limit > len(items) {
			limit = len(items)
		}
		for i := 0; i < limit; i++ {
			trimmed[items[i].Path] = items[i].DeltaBytes
		}
		t.folderDeltas = trimmed
	}
}

func (t *Tracker) evictFileCacheLocked() {
	removed := 0
	target := maxCachedFiles / 4
	for k := range t.fileSizes {
		delete(t.fileSizes, k)
		removed++
		if removed >= target {
			break
		}
	}
}

// EvaluateDiskSample updates the drive metrics and emits a FluctuationEvent if |delta| >= 1 GiB.
func (t *Tracker) EvaluateDiskSample(totalBytes, freeBytes uint64, now time.Time) *FluctuationEvent {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.lastTotal = totalBytes
	t.lastFree = freeBytes

	if !t.hasBaseline {
		t.baselineFree = freeBytes
		t.hasBaseline = true
		t.folderDeltas = make(map[string]int64, 64)
		t.fileDeltas = make(map[string]FileChange, 64)
		return nil
	}

	if t.paused {
		t.baselineFree = freeBytes
		t.folderDeltas = make(map[string]int64, 64)
		t.fileDeltas = make(map[string]FileChange, 64)
		return nil
	}

	// Positive delta means used space increased (free space decreased).
	delta := int64(t.baselineFree) - int64(freeBytes)
	if abs64(delta) < ThresholdBytes {
		return nil
	}

	direction := DirectionIncrease
	if delta < 0 {
		direction = DirectionDecrease
	}

	topFolders := t.topMatchingFoldersLocked(direction, 3)
	topFiles := t.topMatchingFilesLocked(direction, maxTopFiles)
	primary := "System / Protected folder"
	var cause string

	if len(topFolders) > 0 && abs64(topFolders[0].DeltaBytes) >= attribMinBytes {
		primary = topFolders[0].Path
		if direction == DirectionIncrease {
			cause = fmt.Sprintf("Files created or expanded in %s", primary)
		} else {
			cause = fmt.Sprintf("Files deleted or shrunk in %s", primary)
		}
	} else {
		if direction == DirectionIncrease {
			cause = "System / Protected folder (requires Admin for path details)"
		} else {
			cause = "System / Protected cleanup (requires Admin for path details)"
		}
	}

	ev := &FluctuationEvent{
		ID:             fmt.Sprintf("%d", now.UnixNano()),
		Timestamp:      now,
		Direction:      direction,
		DeltaBytes:     delta,
		FreeAfterBytes: freeBytes,
		TotalBytes:     totalBytes,
		PrimaryFolder:  primary,
		CauseSummary:   cause,
		TopFolders:     topFolders,
		TopFiles:       topFiles,
	}

	// Reset cycle baseline and drop all temporary minor folder/file deltas.
	t.baselineFree = freeBytes
	t.folderDeltas = make(map[string]int64, 64)
	t.fileDeltas = make(map[string]FileChange, 64)
	return ev
}

func (t *Tracker) topMatchingFilesLocked(direction string, limit int) []FileChange {
	matches := make([]FileChange, 0, len(t.fileDeltas))
	for _, fc := range t.fileDeltas {
		if direction == DirectionIncrease && fc.DeltaBytes > 0 {
			matches = append(matches, fc)
		} else if direction == DirectionDecrease && (fc.DeltaBytes < 0 || fc.Action == ActionDeleted) {
			matches = append(matches, fc)
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		ai, aj := abs64(matches[i].DeltaBytes), abs64(matches[j].DeltaBytes)
		if ai != aj {
			return ai > aj
		}
		return matches[i].Path < matches[j].Path
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	return matches
}

func (t *Tracker) topMatchingFoldersLocked(direction string, limit int) []FolderDelta {
	matches := make([]FolderDelta, 0, len(t.folderDeltas))
	for path, d := range t.folderDeltas {
		if direction == DirectionIncrease && d > 0 {
			matches = append(matches, FolderDelta{Path: path, DeltaBytes: d})
		} else if direction == DirectionDecrease && d < 0 {
			matches = append(matches, FolderDelta{Path: path, DeltaBytes: d})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		return abs64(matches[i].DeltaBytes) > abs64(matches[j].DeltaBytes)
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	return matches
}

// NormalizeFolder groups a file path to at most 4 segments under C:\ (e.g. C:\Users\ADMIN\Downloads).
func NormalizeFolder(fullPath string) string {
	dir := filepath.Dir(filepath.Clean(fullPath))
	if len(dir) < 3 {
		return `C:\`
	}
	parts := strings.Split(dir, string(filepath.Separator))
	// parts[0] is "C:"
	if len(parts) <= 4 {
		if len(parts) == 1 && strings.HasSuffix(parts[0], ":") {
			return parts[0] + `\`
		}
		return strings.Join(parts, `\`)
	}
	return strings.Join(parts[:4], `\`)
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// Watcher runs real-time monitoring on C:\ and invokes callbacks on updates.
type Watcher struct {
	driveRoot string
	tracker   *Tracker
	onEvent   func(FluctuationEvent)
	onSample  func(DiskSnapshot)

	mu     sync.Mutex
	handle windows.Handle
	cancel context.CancelFunc
}

// NewWatcher creates a Watcher for driveRoot (typically "C:\\").
func NewWatcher(driveRoot string, onEvent func(FluctuationEvent), onSample func(DiskSnapshot)) *Watcher {
	return &Watcher{
		driveRoot: driveRoot,
		tracker:   NewTracker(),
		onEvent:   onEvent,
		onSample:  onSample,
	}
}

// Snapshot returns the latest drive C: snapshot.
func (w *Watcher) Snapshot() DiskSnapshot {
	return w.tracker.Snapshot()
}

// SetPaused pauses or resumes monitoring.
func (w *Watcher) SetPaused(paused bool) {
	w.tracker.SetPaused(paused)
	if w.onSample != nil {
		w.onSample(w.tracker.Snapshot())
	}
}

// IsPaused returns whether monitoring is paused.
func (w *Watcher) IsPaused() bool {
	return w.tracker.IsPaused()
}

// RefreshNow triggers an immediate disk space poll without resetting the active cycle.
func (w *Watcher) RefreshNow() {
	go w.pollOnce()
}

// Start launches the disk space poller and ReadDirectoryChangesW watcher.
func (w *Watcher) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	w.mu.Lock()
	w.cancel = cancel
	w.mu.Unlock()

	// Take an immediate baseline sample.
	w.pollOnce()

	go w.pollLoop(ctx)
	go w.watchFS(ctx)
}

// Stop halts the watcher and closes the directory handle.
func (w *Watcher) Stop() {
	w.mu.Lock()
	if w.cancel != nil {
		w.cancel()
	}
	if w.handle != 0 && w.handle != windows.InvalidHandle {
		_ = windows.CloseHandle(w.handle)
		w.handle = 0
	}
	w.mu.Unlock()
}

func (w *Watcher) pollLoop(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.pollOnce()
		}
	}
}

func (w *Watcher) pollOnce() {
	total, free, err := getDiskSpace(w.driveRoot)
	if err != nil {
		return
	}
	ev := w.tracker.EvaluateDiskSample(total, free, time.Now())
	if ev != nil && w.onEvent != nil {
		w.onEvent(*ev)
	}
	if w.onSample != nil {
		w.onSample(w.tracker.Snapshot())
	}
}

func (w *Watcher) watchFS(ctx context.Context) {
	rootPtr, err := windows.UTF16PtrFromString(w.driveRoot)
	if err != nil {
		return
	}

	h, err := windows.CreateFile(
		rootPtr,
		windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return
	}

	w.mu.Lock()
	w.handle = h
	w.mu.Unlock()

	defer func() {
		w.mu.Lock()
		if w.handle == h {
			_ = windows.CloseHandle(h)
			w.handle = 0
		}
		w.mu.Unlock()
	}()

	buf := make([]byte, readBufSize)
	const notifyFilter = windows.FILE_NOTIFY_CHANGE_FILE_NAME |
		windows.FILE_NOTIFY_CHANGE_SIZE |
		windows.FILE_NOTIFY_CHANGE_LAST_WRITE

	for {
		if ctx.Err() != nil {
			return
		}
		var bytesReturned uint32
		err := windows.ReadDirectoryChanges(
			h,
			&buf[0],
			uint32(len(buf)),
			true,
			notifyFilter,
			&bytesReturned,
			nil,
			0,
		)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if bytesReturned == 0 {
			continue
		}
		w.processNotifyBuffer(buf[:bytesReturned])
	}
}

func (w *Watcher) processNotifyBuffer(buf []byte) {
	offset := uint32(0)
	for {
		if int(offset)+int(unsafe.Sizeof(windows.FileNotifyInformation{})) > len(buf) {
			break
		}
		info := (*windows.FileNotifyInformation)(unsafe.Pointer(&buf[offset]))
		nameBytes := info.FileNameLength
		nameStart := offset + uint32(unsafe.Offsetof(info.FileName))
		if int(nameStart+nameBytes) > len(buf) {
			break
		}

		u16Slice := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[nameStart])), nameBytes/2)
		relPath := syscall.UTF16ToString(u16Slice)
		fullPath := filepath.Join(w.driveRoot, relPath)

		switch info.Action {
		case windows.FILE_ACTION_ADDED, windows.FILE_ACTION_RENAMED_NEW_NAME:
			if st, err := os.Stat(fullPath); err == nil && !st.IsDir() {
				w.tracker.ObserveFileChange(fullPath, st.Size(), true)
			}
		case windows.FILE_ACTION_MODIFIED:
			if st, err := os.Stat(fullPath); err == nil && !st.IsDir() {
				w.tracker.ObserveFileChange(fullPath, st.Size(), false)
			}
		case windows.FILE_ACTION_REMOVED, windows.FILE_ACTION_RENAMED_OLD_NAME:
			w.tracker.ObserveFileRemoved(fullPath)
		}

		if info.NextEntryOffset == 0 {
			break
		}
		offset += info.NextEntryOffset
	}
}

func getDiskSpace(driveRoot string) (totalBytes uint64, freeBytes uint64, err error) {
	ptr, err := windows.UTF16PtrFromString(driveRoot)
	if err != nil {
		return 0, 0, err
	}
	var freeAvail, total, totalFree uint64
	err = windows.GetDiskFreeSpaceEx(ptr, &freeAvail, &total, &totalFree)
	if err != nil {
		return 0, 0, err
	}
	return total, totalFree, nil
}
