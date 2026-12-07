//go:build windows

package disk

import (
	"os"
	"sync"

	"golang.org/x/sys/windows"
)

// FreeSpace returns the free and total bytes of the disk holding path.
func FreeSpace(path string) (free, total int64, err error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	var freeBytes, totalBytes, totalFree uint64
	if err = windows.GetDiskFreeSpaceEx(p, &freeBytes, &totalBytes, &totalFree); err != nil {
		return 0, 0, err
	}
	return int64(freeBytes), int64(totalBytes), nil
}

// FlushFiles makes each file written to staging reach the disk: Windows
// flushes file by file, and has no flush of a disk.
func FlushFiles(files []string, dir string) error {
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		fst error
	)
	sem := make(chan struct{}, 8)
	for _, f := range files {
		wg.Add(1)
		sem <- struct{}{}
		go func(path string) {
			defer wg.Done()
			defer func() { <-sem }()
			err := flushFile(path)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && fst == nil {
				fst = err
			}
		}(f)
	}
	wg.Wait()
	return fst
}

// flushFile flushes one staged object.
func flushFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	err = f.Sync()
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// FlushNames does nothing on Windows: a manifest is flushed as it is
// written, and NTFS keeps the renames before it in its log.
func FlushNames(string) error { return nil }
