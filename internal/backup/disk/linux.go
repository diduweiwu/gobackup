//go:build linux

package disk

import (
	"os"

	"golang.org/x/sys/unix"
)

// syncDisk writes out everything dirty on the disk holding dir.
func syncDisk(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return unix.Syncfs(int(f.Fd()))
}

// FlushFiles makes the files written to staging reach the disk before they
// are given the names the manifests refer to. Linux has no call for files
// alone: the disk's is as good.
func FlushFiles(files []string, dir string) error { return syncDisk(dir) }
