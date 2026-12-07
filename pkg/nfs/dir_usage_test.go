//go:build linux

package nfs

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDirUsageTracker(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a")
	if err := os.WriteFile(f, make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	// hardlink must not be counted twice
	if err := os.Link(f, filepath.Join(dir, "b")); err != nil {
		t.Fatal(err)
	}

	var tr dirUsageTracker
	deadline := time.Now().Add(5 * time.Second)
	for {
		used, complete := tr.Used("vol", dir)
		if complete {
			if used < 1<<20 || used >= 2<<20 {
				t.Fatalf("unexpected used %d", used)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("walk did not complete")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
