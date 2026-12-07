package repo

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/klauspost/compress/zstd"

	"ibackup/internal/backup/disk"
	"ibackup/internal/backup/model"
)

// CompressedExt marks an object stored zstd-compressed. The hash in its
// name is of the content as it is, so a repo can hold both kinds.
const CompressedExt = ".zst"

// Staged is a file written to staging, waiting for its final name.
type Staged struct {
	tmp, final string
}

// Stage copies the content of path into the repo's staging folder while
// hashing it, and fills in the entry's hash, size, time and mode. The hash
// and the size are of the content as it is; compressed, the content is
// written zstd-compressed, named by its hash and CompressedExt. A file
// that changes while it is read is read again, up to three times.
func Stage(repo, path string, e *model.Entry, compress bool) (Staged, error) {
	var changing error
	for attempt := 0; attempt < 3; attempt++ {
		before, err := os.Lstat(path)
		if err != nil {
			return Staged{}, err
		}
		f, err := os.Open(path)
		if err != nil {
			return Staged{}, err
		}
		tmp, err := os.CreateTemp(StagingPath(repo), "in-*")
		if err != nil {
			f.Close()
			return Staged{}, err
		}
		// The hash is of the content as it is, whatever reaches the disk.
		h := sha256.New()
		in := io.TeeReader(f, h)
		var out io.Writer = tmp
		var zw *zstd.Encoder
		if compress {
			if zw, err = zstd.NewWriter(tmp, zstd.WithEncoderLevel(zstd.SpeedDefault)); err != nil {
				f.Close()
				tmp.Close()
				os.Remove(tmp.Name())
				return Staged{}, err
			}
			out = zw
		}
		n, err := io.CopyBuffer(out, in, make([]byte, 1<<20))
		if err == nil && zw != nil {
			err = zw.Close() // writes the frame out
		}
		f.Close()
		if err == nil {
			err = tmp.Close()
		} else {
			tmp.Close()
		}
		if err != nil {
			os.Remove(tmp.Name())
			return Staged{}, err
		}
		after, err := os.Lstat(path)
		if err != nil || after.Size() != before.Size() || after.ModTime() != before.ModTime() {
			os.Remove(tmp.Name())
			changing = errors.New("文件在备份时一直在变化")
			continue
		}
		e.Hash, e.Size, e.ModTime, e.Mode = hex.EncodeToString(h.Sum(nil)), n, before.ModTime().UnixNano(), uint32(before.Mode().Perm())
		final := ObjectPath(repo, e.Hash)
		if compress {
			final += CompressedExt
		}
		return Staged{tmp: tmp.Name(), final: final}, nil
	}
	return Staged{}, changing
}

// Commit makes what was staged reach the disk, then gives each object its
// final name, so an object with its final name is always whole. One that is
// there already was written by an earlier backup: its new copy is dropped.
func Commit(repo string, staged []Staged) error {
	if len(staged) == 0 {
		return nil
	}
	paths := make([]string, len(staged))
	for i, s := range staged {
		paths[i] = s.tmp
	}
	if err := disk.FlushFiles(paths, repo); err != nil {
		return err
	}
	for _, s := range staged {
		if err := os.MkdirAll(filepath.Dir(s.final), 0o755); err != nil {
			return err
		}
		if _, err := os.Lstat(s.final); err == nil {
			os.Remove(s.tmp) // the content was already there
			continue
		}
		if err := os.Rename(s.tmp, s.final); err != nil {
			return err
		}
	}
	return disk.FlushNames(repo)
}
