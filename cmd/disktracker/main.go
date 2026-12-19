package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"

	"disktracker/internal/monitor"
	"disktracker/internal/storage"
	"disktracker/internal/ui"

	"golang.org/x/sys/windows"
)

func main() {
	// Pin the main goroutine to a single OS thread so Win32 HWND message queues
	// (CreateWindowExW, tray callbacks, GetMessageW) never lose thread affinity.
	runtime.LockOSThread()

	// Keep Go GC aggressive so resident memory stays well under 20 MB.
	debug.SetGCPercent(20)
	debug.SetMemoryLimit(12 * 1024 * 1024)

	// Ensure single running instance.
	mutexName, _ := windows.UTF16PtrFromString(`Local\DiskTrackerSingleInstanceMutex`)
	hMutex, err := windows.CreateMutex(nil, true, mutexName)
	if err == windows.ERROR_ALREADY_EXISTS {
		if hMutex != 0 {
			_ = windows.CloseHandle(hMutex)
		}
		return
	}
	if hMutex != 0 {
		defer windows.CloseHandle(hMutex)
	}

	storePath, err := storage.DefaultPath()
	if err != nil {
		storePath = filepath.Join(os.TempDir(), "DiskTracker", "logs.json")
	}
	store, err := storage.NewStore(storePath)
	if err != nil {
		return
	}

	cfgPath, err := storage.DefaultConfigPath()
	if err != nil {
		cfgPath = filepath.Join(os.TempDir(), "DiskTracker", "config.json")
	}
	cfg, err := storage.NewConfigStore(cfgPath)
	if err != nil {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var popup *ui.Popup
	watcher := monitor.NewWatcher(
		`C:\`,
		func(ev monitor.FluctuationEvent) {
			_ = store.Add(ev)
			ui.TrimWorkingSet()
			if popup != nil {
				popup.Refresh()
			}
		},
		func(_ monitor.DiskSnapshot) {
			if popup != nil {
				popup.Refresh()
			}
		},
	)

	popup, err = ui.NewPopup(store, cfg, watcher, func() {
		watcher.Stop()
		cancel()
	})
	if err != nil {
		return
	}

	watcher.Start(ctx)
	ui.RunMessageLoop()
	watcher.Stop()
}
