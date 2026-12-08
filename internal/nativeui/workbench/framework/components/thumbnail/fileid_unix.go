//go:build unix

package thumbnail

import (
	"io/fs"
	"syscall"
)

// fileID is the file's inode where the platform has one. It rides in the cache
// key so a rename of the same file reuses its thumbnail even if both paths are
// on screen for a frame.
func fileID(info fs.FileInfo) uint64 {
	if info == nil {
		return 0
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Ino)
	}
	return 0
}
