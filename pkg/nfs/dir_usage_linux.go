//go:build linux

package nfs

import (
	"io/fs"
	"syscall"
)

// allocatedSize returns allocated bytes (st_blocks*512), inode and link count.
func allocatedSize(info fs.FileInfo) (size int64, ino uint64, nlink uint64) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size(), 0, 1
	}
	return int64(st.Blocks) * 512, uint64(st.Ino), uint64(st.Nlink) //nolint:unconvert // field types differ per platform
}
