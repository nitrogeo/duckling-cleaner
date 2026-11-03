//go:build !linux

package scan

import "io/fs"

type inodeKey struct {
	dev uint64
	ino uint64
	ok  bool
}

// statOf falls back to logical size on platforms without st_blocks. Callers
// must treat Allocated as "not separately measured" there.
func statOf(info fs.FileInfo) (allocated int64, nlink uint64, key inodeKey) {
	return info.Size(), 1, inodeKey{}
}
