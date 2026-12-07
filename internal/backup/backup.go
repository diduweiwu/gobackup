// Package backup keeps versioned, deduplicated copies of files and folders
// on a backup disk, and restores them to where they came from.
//
// A Job names the files and folders to back up, its sources, and the folder
// on the backup disk that keeps them. Under that folder the repo package
// keeps the job as it was, the contents of every file by their hash, and a
// manifest per backup. This package is what the app does with all that:
// Backup, Restore, Prune, and finding a job on a disk.
//
// The engine is in packages by what they know: model has its words, disk
// what differs from one operating system to another, repo the folder on the
// backup disk, and scan how the sources are walked.
package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"time"

	"ibackup/internal/backup/disk"
	"ibackup/internal/backup/model"
	"ibackup/internal/backup/repo"
	"ibackup/internal/backup/scan"
)

// ErrNoDest is returned when the job's destination is not a folder that is
// there, as when its disk is unplugged.
var ErrNoDest = errors.New("备份位置现在不可用:请连接备份磁盘,或为这个任务更换备份位置")

// ErrNoSources is returned when a job has nothing to back up.
var ErrNoSources = errors.New("这个任务还没有添加要备份的文件或文件夹")

// ErrNothingRead is returned when none of the sources could be read.
var ErrNothingRead = errors.New("没有读到任何要备份的文件,请检查备份内容是否还存在")

// Phase is what a backup or a restore is doing.
type Phase string

// The phases of a backup or a restore, in order.
const (
	PhaseScan   Phase = "scan"   // walking the sources
	PhaseCopy   Phase = "copy"   // reading and writing files
	PhaseFinish Phase = "finish" // writing the manifest
)

// Update is the progress of a backup or a restore, reported as it goes.
type Update struct {
	Phase      Phase
	Files      int64 // done so far
	TotalFiles int64
	Bytes      int64 // done so far
	TotalBytes int64
	Path       string // the path of the moment, below its source
}

// Fraction is the share of the work done, from 0 to 1; 0 when not known.
func (u Update) Fraction() float64 {
	if u.TotalBytes <= 0 {
		return 0
	}
	if u.Bytes >= u.TotalBytes {
		return 1
	}
	return float64(u.Bytes) / float64(u.TotalBytes)
}

// Options configures Backup.
type Options struct {
	// Progress, when set, is called from the goroutine of the backup as it
	// goes: it should return at once.
	Progress func(Update)
}

// NoSpaceError says the backup disk has less room than the backup needs.
type NoSpaceError struct {
	Need, Free int64
}

func (e *NoSpaceError) Error() string {
	return fmt.Sprintf("备份磁盘空间不足:这次要写入约 %s,磁盘只剩 %s", FormatSize(e.Need), FormatSize(e.Free))
}

func report(opts *Options, u Update) {
	if opts != nil && opts.Progress != nil {
		opts.Progress(u)
	}
}

// freeSpace is disk.FreeSpace, as a variable so that tests can make a small disk.
var freeSpace = disk.FreeSpace

// sameAs says whether the previous snapshot stored e just as it is now, by
// its path, size and time: then its content is in the repo already.
func sameAs(prev map[string]model.Entry, e model.Entry) bool {
	p, ok := prev[e.Key()]
	return ok && p.Hash != "" && p.Size == e.Size && p.ModTime == e.ModTime
}

// Backup makes a snapshot of the job's sources in the job's repo. Files the
// previous snapshot stored unchanged are not read again, and a file whose
// content is already in the repo is not written again.
//
// It returns the snapshot and what went wrong for single paths; an error
// means no snapshot was written.
func Backup(ctx context.Context, job *model.Job, opts *Options) (snap *model.Snapshot, warnings []model.Warning, err error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if len(job.Sources) == 0 {
		return nil, nil, ErrNoSources
	}
	// The backup must not read its own files, as it would when the location
	// is in what is backed up: a job may come with such paths from a list.
	if overlaps := overlapsOnDisk(job); len(overlaps) > 0 {
		return nil, nil, &OverlapError{Overlaps: overlaps}
	}
	// A disk that is not there must not be made: on some systems the folder
	// of an unplugged disk can be created, on the computer's own disk.
	if info, err := os.Stat(model.ExpandHome(job.Dest)); err != nil || !info.IsDir() {
		return nil, nil, ErrNoDest
	}
	started := time.Now()
	dir := job.Repo()
	if err := repo.Prepare(dir); err != nil {
		return nil, nil, fmt.Errorf("无法在备份位置创建目录: %w", err)
	}
	staging, err := repo.ResetStaging(dir)
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(staging)

	report(opts, Update{Phase: PhaseScan})
	seen := 0
	entries, warnings := scan.Scan(job.Sources, func(n int, path string) {
		if n-seen >= 200 {
			seen = n
			report(opts, Update{Phase: PhaseScan, Files: int64(n), Path: path})
		}
	})
	if len(entries) == 0 {
		return nil, warnings, ErrNothingRead
	}

	prev := previous(dir)
	var need int64
	for _, e := range entries {
		if e.Type == model.File && !sameAs(prev, e) {
			need += e.Size
		}
	}
	if free, _, err := freeSpace(dir); err == nil && free < need {
		return nil, warnings, &NoSpaceError{Need: need, Free: free}
	}

	// Read what changed into staging; the rest keeps the hash it had.
	roots := sourcePaths(job)
	var staged []repo.Staged
	var newSize int64
	var doneFiles, doneBytes int64
	totalFiles, totalBytes := count(entries)
	for i := range entries {
		e := &entries[i]
		if e.Type != model.File {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, warnings, err
		}
		if sameAs(prev, *e) {
			e.Hash = prev[e.Key()].Hash
		} else {
			path := model.Under(roots, *e)
			s, err := repo.Stage(dir, path, e, job.Compress)
			if err != nil {
				warnings = append(warnings, model.Warning{Path: path, Message: "备份失败:" + cause(err)})
				e.Hash = "" // taken out of the snapshot below
			} else {
				staged = append(staged, s)
				newSize += e.Size
			}
		}
		doneFiles++
		doneBytes += e.Size
		report(opts, Update{Phase: PhaseCopy, Files: doneFiles, TotalFiles: int64(totalFiles), Bytes: doneBytes, TotalBytes: totalBytes, Path: e.Rel})
	}
	entries = withoutFailures(entries)
	files, size := count(entries)
	dirs := 0
	for _, e := range entries {
		if e.Type == model.Dir {
			dirs++
		}
	}

	// What is in staging reaches the disk before anything names it.
	report(opts, Update{Phase: PhaseFinish, Files: doneFiles, TotalFiles: int64(files), Bytes: size, TotalBytes: size})
	if err := repo.Commit(dir, staged); err != nil {
		return nil, warnings, fmt.Errorf("无法把数据写入备份磁盘: %w", err)
	}

	now := time.Now()
	snap = &model.Snapshot{
		// The ID starts with the UTC time, so that the names of the manifests
		// sort as their snapshots go; the suffix tells two apart within a tick.
		ID: now.UTC().Format("20060102T150405.000000000") + "-" + model.NewID()[:4], Time: now,
		Host: model.Hostname(), Platform: runtime.GOOS, JobName: job.Name,
		Sources: append([]model.Source(nil), job.Sources...),
		Files:   files, Dirs: dirs, Size: size, NewSize: newSize,
		Duration: time.Since(started).Seconds(), Warnings: len(warnings),
		Entries: entries,
	}
	if err := repo.WriteJobFile(job); err != nil {
		return nil, warnings, fmt.Errorf("无法写入任务信息: %w", err)
	}
	if err := repo.Write(dir, snap); err != nil {
		return nil, warnings, fmt.Errorf("无法写入备份记录: %w", err)
	}
	return snap, warnings, nil
}

// sourcePaths is the roots of a job's sources, as the paths are on this
// computer: the lists may store the home of the user below "~".
func sourcePaths(job *model.Job) []string {
	paths := make([]string, len(job.Sources))
	for i, src := range job.Sources {
		paths[i] = model.ExpandHome(src.Path)
	}
	return paths
}

// previous keys the files of the newest snapshot by source and path, or
// returns nil when there is none or it cannot be read.
func previous(dir string) map[string]model.Entry {
	snaps, err := repo.List(dir)
	if err != nil || len(snaps) == 0 {
		return nil
	}
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].Time.Before(snaps[j].Time) })
	last, err := repo.Load(dir, snaps[len(snaps)-1].ID)
	if err != nil {
		return nil
	}
	m := make(map[string]model.Entry, len(last.Entries))
	for _, e := range last.Entries {
		if e.Type == model.File {
			m[e.Key()] = e
		}
	}
	return m
}

func count(entries []model.Entry) (files int, size int64) {
	for _, e := range entries {
		if e.Type == model.File {
			files++
			size += e.Size
		}
	}
	return files, size
}

// withoutFailures takes out the files that could not be backed up, which
// have no hash, and so nothing points at them.
func withoutFailures(entries []model.Entry) []model.Entry {
	out := entries[:0]
	for _, e := range entries {
		if e.Type != model.File || e.Hash != "" {
			out = append(out, e)
		}
	}
	return out
}

// cause strips the path that an os.PathError repeats.
func cause(err error) string {
	var perr *os.PathError
	if errors.As(err, &perr) && perr.Err != nil {
		return perr.Err.Error()
	}
	return err.Error()
}
