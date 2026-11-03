//go:build linux

package scan

import (
	"io/fs"
	"syscall"
)

// inodeKey identifies a file by filesystem identity, not by path, so hardlinks
// are counted once.
type inodeKey struct {
	dev uint64
	ino uint64
	ok  bool
}

// statOf returns allocated bytes (disk blocks), the hardlink count, and the
// inode identity. Allocated is what du reports; it is not guaranteed
// reclaimable space.
func statOf(info fs.FileInfo) (allocated int64, nlink uint64, key inodeKey) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size(), 1, inodeKey{}
	}
	return int64(st.Blocks) * 512, uint64(st.Nlink), inodeKey{dev: uint64(st.Dev), ino: uint64(st.Ino), ok: true}
}
