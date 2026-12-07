//go:build !windows

package disk

import (
	"syscall"
)

// FreeSpace returns the free and total bytes of the disk holding path.
func FreeSpace(path string) (free, total int64, err error) {
	var st syscall.Statfs_t
	if err = syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	block := int64(st.Bsize)
	return int64(st.Bavail) * block, int64(st.Blocks) * block, nil
}

// FlushNames makes the names given in the folder reach the disk.
func FlushNames(dir string) error { return syncDisk(dir) }
