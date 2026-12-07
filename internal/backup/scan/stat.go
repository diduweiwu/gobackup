package scan

import (
	"os"
	"path/filepath"

	"ibackup/internal/backup/model"
)

// SourceStatus tells whether a source is still where the job says.
type SourceStatus int

// What became of a source's path.
const (
	// SourceMissing: nothing is there.
	SourceMissing SourceStatus = iota
	// SourceFolder is a folder.
	SourceFolder
	// SourceFile is a file.
	SourceFile
)

// Stat classifies a source's path, which may be stored below "~".
func Stat(path string) SourceStatus {
	info, err := os.Lstat(model.ExpandHome(path))
	if err != nil {
		return SourceMissing
	}
	if info.IsDir() {
		return SourceFolder
	}
	return SourceFile
}

// Measure walks a folder, which may be stored below "~", and returns the
// number and total size of the files in it. A file is one file of its size.
func Measure(path string) (files int, size int64) {
	path = model.ExpandHome(path)
	if Stat(path) == SourceFile {
		if info, err := os.Lstat(path); err == nil {
			return 1, info.Size()
		}
		return 0, 0
	}
	filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			files++
			if info, err := d.Info(); err == nil {
				size += info.Size()
			}
		}
		return nil
	})
	return files, size
}
