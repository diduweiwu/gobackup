package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/klauspost/compress/zstd"

	"ibackup/internal/backup/model"
	"ibackup/internal/backup/repo"
)

// TargetStatus tells what became of a source's original location.
type TargetStatus int

// What a source's original location is now.
const (
	// TargetOK: it is there.
	TargetOK TargetStatus = iota
	// TargetCreate: it is missing, but can be made where it was.
	TargetCreate
	// TargetMissing: its disk is not there, so a location has to be chosen.
	TargetMissing
)

// Target is where one source of a snapshot goes when it is restored.
type Target struct {
	Source   model.Source
	Original string // the path the source had when it was backed up
	Target   string // where it is restored; "" when it has to be chosen
	Status   TargetStatus
}

// PlanTargets says, for each source of the snapshot, whether it can go back
// to where it came from. A source stored below "~" names the home of this
// computer's user.
func PlanTargets(snap *model.Snapshot) []Target {
	targets := make([]Target, len(snap.Sources))
	for i, src := range snap.Sources {
		status, where := locate(model.ExpandHome(src.Path))
		targets[i] = Target{Source: src, Original: src.Path, Target: where, Status: status}
	}
	return targets
}

// locate classifies a path: there, missing but makeable where it is, or not
// makeable, as on a disk that is not mounted. A path is makeable when its
// nearest folder that is there takes new ones; a path whose parent is a
// file is not.
func locate(path string) (TargetStatus, string) {
	if _, err := os.Lstat(path); err == nil {
		return TargetOK, path
	}
	dir := filepath.Dir(path)
	for {
		if info, err := os.Stat(dir); err == nil {
			if info.IsDir() && writable(dir) {
				return TargetCreate, path
			}
			return TargetMissing, ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return TargetMissing, "" // the root itself is not there
		}
		dir = parent
	}
}

// writable is canWrite, as a variable for tests.
var writable = canWrite

// canWrite says whether folders can be made in dir, by making one: that
// tells on every disk, whatever keeps others from writing there.
func canWrite(dir string) bool {
	tmp, err := os.MkdirTemp(dir, ".ibackup-probe-*")
	if err != nil {
		return false
	}
	os.Remove(tmp)
	return true
}

// Remap puts a source under a folder the user chose: folder/<its name>.
func Remap(original, folder string) string {
	return filepath.Join(folder, filepath.Base(original))
}

// Conflict is something already at the place a snapshot's entry goes.
type Conflict struct {
	Entry    model.Entry
	Target   string
	Existing os.FileInfo
	// Blocked when a file is where a folder should go, or a folder where a
	// file should go; otherwise a different file is where one should go.
	Blocked bool
}

// CheckRestore looks at where the snapshot would go and returns the entries
// that find something else in their place, and how many find a file that is
// already the same, as its size and time say.
func CheckRestore(snap *model.Snapshot, targets []string) (conflicts []Conflict, same int) {
	for _, e := range snap.Entries {
		target := model.Under(targets, e)
		info, err := os.Lstat(target)
		if err != nil {
			continue // not there, or not to be known: restoring reports it
		}
		switch e.Type {
		case model.File:
			switch {
			case !info.Mode().IsRegular():
				conflicts = append(conflicts, Conflict{e, target, info, true})
			case isSame(info, e):
				same++
			default:
				conflicts = append(conflicts, Conflict{e, target, info, false})
			}
		case model.Dir:
			if !info.IsDir() {
				conflicts = append(conflicts, Conflict{e, target, info, true})
			}
		case model.Symlink:
			if info.IsDir() {
				conflicts = append(conflicts, Conflict{e, target, info, true})
			} else if old, err := os.Readlink(target); err != nil || old != e.Target {
				conflicts = append(conflicts, Conflict{e, target, info, false})
			}
		}
	}
	return conflicts, same
}

// isSame says whether the file at target seems to be the snapshot's file
// already, by its size and time. A second apart is the same: some disks keep
// only the second.
func isSame(info os.FileInfo, e model.Entry) bool {
	return info.Size() == e.Size && absDiff(info.ModTime().UnixNano(), e.ModTime) < int64(time.Second)
}

func absDiff(a, b int64) int64 {
	if a > b {
		return a - b
	}
	return b - a
}

// RestoreOptions configures Restore.
type RestoreOptions struct {
	Progress func(Update)
	// Overwrite says whether the entry at target, which is not the
	// snapshot's, gives way to it. Nil keeps everything that is there.
	Overwrite func(target string) bool
	// Trash, when set, takes a file away before the snapshot's replaces
	// it. One it cannot take is replaced where it is.
	Trash func(path string) error
	// Rewrite writes the files that seem to be there already, as their size
	// and time say, for a file that went bad without changing either.
	Rewrite bool
}

// RestoreResult is what a restore did.
type RestoreResult struct {
	Files      int64 // files written
	Bytes      int64
	Skipped    int64 // left as they were: already the same, or kept by the user
	Replaced   int   // existing files and links given way to
	Trashed    int   // of those, taken by Trash
	TrashFails int   // of those, replaced in place because Trash could not take them
	Errors     []model.Warning
}

// Restore puts a snapshot's files, folders and links back under targets, one
// per source of the snapshot, as PlanTargets describes them. What is there
// and not in the snapshot stays.
func Restore(ctx context.Context, snap *model.Snapshot, repoDir string, targets []string, opts *RestoreOptions) (*RestoreResult, error) {
	if opts == nil {
		opts = &RestoreOptions{}
	}
	if len(targets) != len(snap.Sources) {
		return nil, fmt.Errorf("每个来源都需要一个恢复位置")
	}
	res := &RestoreResult{}
	var totalFiles, totalBytes int64
	for _, e := range snap.Entries {
		if e.Type == model.File {
			totalFiles++
			totalBytes += e.Size
		}
	}
	var doneFiles, doneBytes int64
	tick := func(e model.Entry) {
		if e.Type == model.File {
			doneFiles++
			doneBytes += e.Size
		}
		report(&Options{Progress: opts.Progress}, Update{Phase: PhaseCopy, Files: doneFiles, TotalFiles: totalFiles, Bytes: doneBytes, TotalBytes: totalBytes, Path: e.Rel})
	}
	warn := func(e model.Entry, target string, err error) {
		res.Errors = append(res.Errors, model.Warning{Path: target, Message: err.Error()})
		tick(e)
	}
	var made []model.Entry // folders made, for their times at the end

	for _, e := range snap.Entries {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		target := model.Under(targets, e)
		info, err := os.Lstat(target)
		there := err == nil
		switch e.Type {
		case model.Dir:
			if there && !info.IsDir() {
				if opts.Overwrite == nil || !opts.Overwrite(target) {
					warn(e, target, errors.New("被同名文件占用,文件夹没有恢复"))
					continue
				}
				if err := os.Remove(target); err != nil {
					warn(e, target, err)
					continue
				}
				there = false
			}
			if !there {
				if err := os.MkdirAll(target, fileMode(e.Mode)); err != nil {
					warn(e, target, err)
					continue
				}
				made = append(made, e)
			}
		case model.File:
			if there {
				if info.Mode().IsRegular() && isSame(info, e) && !opts.Rewrite {
					res.Skipped++
					tick(e)
					continue
				}
				if opts.Overwrite == nil || !opts.Overwrite(target) {
					res.Skipped++
					tick(e)
					continue
				}
				if info.IsDir() {
					if err := os.RemoveAll(target); err != nil {
						warn(e, target, err)
						continue
					}
				} else {
					if err := take(opts, target, res); err != nil {
						warn(e, target, err)
						continue
					}
				}
				res.Replaced++
			}
			if err := writeFile(repoDir, target, e); err != nil {
				warn(e, target, err)
				continue
			}
			res.Files++
			res.Bytes += e.Size
			tick(e)
		case model.Symlink:
			if there {
				if !info.IsDir() && isSameLink(target, e) && !opts.Rewrite {
					tick(e)
					continue
				}
				if opts.Overwrite == nil || !opts.Overwrite(target) || info.IsDir() {
					tick(e)
					continue
				}
				if err := os.Remove(target); err != nil {
					warn(e, target, err)
					continue
				}
				res.Replaced++
			}
			if err := makeLink(target, e); err != nil {
				warn(e, target, err)
				continue
			}
			tick(e)
		}
	}

	// The folders' times go back last, deepest first: putting a file in a
	// folder changes its time.
	for i := len(made) - 1; i >= 0; i-- {
		e := made[i]
		os.Chtimes(model.Under(targets, e), e.Time(), e.Time())
	}
	return res, nil
}

// take removes what is about to be replaced: to the trash when there is one
// that takes it.
func take(opts *RestoreOptions, target string, res *RestoreResult) error {
	if opts.Trash == nil {
		return nil
	}
	if err := opts.Trash(target); err != nil {
		res.TrashFails++
		return nil
	}
	res.Trashed++
	return nil
}

func isSameLink(target string, e model.Entry) bool {
	old, err := os.Readlink(target)
	return err == nil && old == e.Target
}

func makeLink(target string, e model.Entry) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.Symlink(e.Target, target)
}

// fileMode is the permission bits of an entry, for a folder made or a file written.
func fileMode(mode uint32) os.FileMode {
	m := os.FileMode(mode).Perm()
	if m == 0 {
		return 0o755
	}
	return m
}

// openObject opens the content of a hash as it was written: an object
// stored compressed opens through its decompressor.
func openObject(repoDir, hash string) (io.ReadCloser, error) {
	f, err := os.Open(repo.ObjectPath(repoDir, hash))
	if err == nil {
		return f, nil
	}
	zf, zerr := os.Open(repo.ObjectPath(repoDir, hash) + repo.CompressedExt)
	if zerr != nil {
		return nil, fmt.Errorf("读不到备份数据: %w", err)
	}
	zr, zerr := zstd.NewReader(zf)
	if zerr != nil {
		zf.Close()
		return nil, fmt.Errorf("读不到备份数据: %w", zerr)
	}
	return readCloser{Decoder: zr, file: zf}, nil
}

// readCloser closes a decompressor and the file it reads together.
type readCloser struct {
	*zstd.Decoder
	file *os.File
}

func (r readCloser) Close() error {
	r.Decoder.Close()
	return r.file.Close()
}

// writeFile copies the object of the entry to target through a temporary
// file beside it, so target is either what it was or the whole of the file.
func writeFile(repoDir, target string, e model.Entry) error {
	in, err := openObject(repoDir, e.Hash)
	if err != nil {
		return err
	}
	defer in.Close()
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "."+filepath.Base(target)+".ibackup-"+model.NewID()[:6]+".tmp")
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fileMode(e.Mode))
	if err != nil {
		return err
	}
	_, err = copyFile(out, in)
	if err == nil {
		err = out.Close()
	} else {
		out.Close()
	}
	if err == nil {
		err = os.Chtimes(tmp, e.Time(), e.Time())
	}
	if err == nil {
		err = replace(tmp, target)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

func copyFile(dst io.Writer, src io.Reader) (int64, error) {
	return io.CopyBuffer(dst, src, make([]byte, 1<<20))
}

// replace renames tmp over target. A target that is read-only, as a file
// restored once with its times and modes and not written since, gives way
// once it can be written.
func replace(tmp, target string) error {
	err := os.Rename(tmp, target)
	if err == nil {
		return nil
	}
	if info, statErr := os.Lstat(target); statErr == nil && !info.IsDir() && info.Mode().Perm()&0o200 == 0 {
		os.Chmod(target, info.Mode().Perm()|0o200)
		err = os.Rename(tmp, target)
	}
	return err
}
