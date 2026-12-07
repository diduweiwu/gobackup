// Package disk is what an operating system does differently with files on
// a disk: how much room a folder's disk has left, and how what was written
// is made to reach the disk.
package disk

import (
	"os"
	"path/filepath"
)

// WriteFileAtomic writes data to path through a temporary file, so that path
// is either the file it was or the whole of data.
func WriteFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if syncErr := f.Sync(); err == nil {
		err = syncErr
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return FlushNames(filepath.Dir(path))
}
