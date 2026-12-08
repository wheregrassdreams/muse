//go:build !unix

package thumbnail

import "io/fs"

// fileID is unavailable on this platform; modification time and size still
// identify a file's contents for the thumbnail cache.
func fileID(fs.FileInfo) uint64 { return 0 }
