package nfs

import (
	"io/fs"
	"maps"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/klog/v2"
)

// entries not queried for this long are dropped (volume most likely unpublished)
const dirUsageEntryTTL = time.Hour

type dirUsageEntry struct {
	running  bool
	done     bool  // at least one full walk finished
	used     int64 // result of the last finished walk
	progress atomic.Int64
	lastSeen time.Time
}

// dirUsageTracker measures used bytes of a volume by walking it with filepath.WalkDir in the
// background. Walks can take minutes on big shares, so callers never wait:
// they get the last finished result, or the running counter before the first
// walk is done.
type dirUsageTracker struct {
	mu      sync.Mutex
	entries map[string]*dirUsageEntry
}

// Used returns the best-known used bytes for the volume and starts a new walk
// if none is running. complete is false while only a partial count is known.
func (t *dirUsageTracker) Used(volumeID, path string) (used int64, complete bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.entries == nil {
		t.entries = map[string]*dirUsageEntry{}
	}
	now := time.Now()
	maps.DeleteFunc(t.entries, func(_ string, e *dirUsageEntry) bool {
		return !e.running && now.Sub(e.lastSeen) > dirUsageEntryTTL
	})

	e, ok := t.entries[volumeID]
	if !ok {
		e = &dirUsageEntry{}
		t.entries[volumeID] = e
	}
	e.lastSeen = now
	if !e.running {
		e.running = true
		e.progress.Store(0)
		go t.walk(volumeID, e, path)
	}
	if e.done {
		return e.used, true
	}
	return e.progress.Load(), false
}

func (t *dirUsageTracker) walk(volumeID string, e *dirUsageEntry, root string) {
	start := time.Now()
	seen := map[uint64]struct{}{} // hardlinked inodes already counted
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err // root is gone, don't publish a bogus result
			}
			return nil // skip unreadable entries, keep walking
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		size, ino, nlink := allocatedSize(info)
		if nlink > 1 && !d.IsDir() {
			if _, ok := seen[ino]; ok {
				return nil
			}
			seen[ino] = struct{}{}
		}
		e.progress.Add(size)
		return nil
	})

	t.mu.Lock()
	defer t.mu.Unlock()
	e.running = false
	if err != nil {
		klog.Warningf("dir usage: walk of volume %s path %s failed: %v", volumeID, root, err)
		return
	}
	e.used = e.progress.Load()
	e.done = true
	klog.V(4).Infof("dir usage: volume %s path %s used %d bytes, took %v", volumeID, root, e.used, time.Since(start))
}
