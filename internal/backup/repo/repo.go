// Package repo is a job's folder on its backup disk, where the job keeps:
//
//	job.json    the job as it was, with the original path of every source
//	objects/    the contents of every file, named by their SHA-256, each once
//	snapshots/  one JSON manifest per backup, listing what it holds and where
//	            each file came from
//	staging/    objects of the backup under way; empty between backups
//
// A snapshot lists every file, folder and symbolic link of the sources with
// the path it had, so the disk describes itself: another computer can find
// the job on it.
package repo

import (
	"os"
	"path/filepath"
)

// FormatVersion is the version of the layout on the disk, written in job.json.
const FormatVersion = 1

// The names of the repo's files and folders.
const (
	JobFile      = "job.json"
	ObjectsDir   = "objects"
	SnapshotsDir = "snapshots"
	StagingDir   = "staging"
)

// ObjectPath is where the content with this hash is kept.
func ObjectPath(repo, hash string) string {
	return filepath.Join(repo, ObjectsDir, hash[:2], hash)
}

// SnapshotPath is the manifest of the snapshot id.
func SnapshotPath(repo, id string) string { return filepath.Join(repo, SnapshotsDir, id+".json") }

// StagingPath is the repo's staging folder.
func StagingPath(repo string) string { return filepath.Join(repo, StagingDir) }

// Exists says whether the repo is on its disk: its job.json is there.
func Exists(repo string) bool {
	_, err := os.Stat(filepath.Join(repo, JobFile))
	return err == nil
}

// HasObjects says whether the repo has a folder of objects, as one that was
// backed up to has.
func HasObjects(repo string) bool {
	info, err := os.Stat(filepath.Join(repo, ObjectsDir))
	return err == nil && info.IsDir()
}

// Prepare makes what a backup writes in: the objects and the snapshots.
func Prepare(repo string) error {
	for _, d := range []string{filepath.Join(repo, ObjectsDir), filepath.Join(repo, SnapshotsDir)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// ResetStaging empties the repo's staging folder and returns its path:
// whatever is in staging belongs to a backup that did not finish.
func ResetStaging(repo string) (string, error) {
	staging := StagingPath(repo)
	if err := os.RemoveAll(staging); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return "", err
	}
	return staging, nil
}
