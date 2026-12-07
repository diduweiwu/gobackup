//go:build !windows && !linux

package disk

import "syscall"

// syncDisk writes out everything dirty: sync of the whole system, as macOS
// has no sync of one disk.
func syncDisk(string) error { return syscall.Sync() }

// FlushFiles makes the files written to staging reach the disk before they
// are given the names the manifests refer to.
func FlushFiles(files []string, dir string) error { return syscall.Sync() }
