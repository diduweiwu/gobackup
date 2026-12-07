package backup

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ibackup/internal/backup/model"
	"ibackup/internal/backup/repo"
)

// A job that compresses stores new objects under the extension, keeps the
// hash and size of the content as it is, and restores the content whole.
// Objects written before the choice, and after it was taken back, are raw:
// a repo can hold both, and every version restores.
func TestAJobCanCompressItsBackupsAndStillRestoreThem(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "项目")
	words := "alpha beta gamma delta epsilon zeta eta theta"
	writeFileAt(t, filepath.Join(src, "a.txt"), words, t1)
	job := &model.Job{ID: "job1", Name: "工作", Dest: filepath.Join(root, "盘"),
		Sources: []model.Source{{Path: src}}}
	if err := os.MkdirAll(job.Dest, 0o755); err != nil {
		t.Fatal(err)
	}

	// The first backup, uncompressed.
	first, _ := run(t, job)
	var raw string
	for _, e := range first.Entries {
		if e.Type == model.File && e.Rel == "a.txt" {
			raw = repo.ObjectPath(job.Repo(), e.Hash)
		}
	}
	if _, err := os.Stat(raw); err != nil {
		t.Fatalf("the raw object is not where its hash says: %v", err)
	}

	// The file changes, and the job starts compressing.
	job.Compress = true
	writeFileAt(t, filepath.Join(src, "b.txt"), words+" iota\n", t2)
	second, _ := run(t, job)
	var compressed string
	for _, e := range second.Entries {
		if e.Type == model.File && e.Rel == "b.txt" {
			compressed = repo.ObjectPath(job.Repo(), e.Hash) + repo.CompressedExt
		}
	}
	if data, err := os.ReadFile(compressed); err != nil || !bytes.Equal(data[:4], []byte{0x28, 0xB5, 0x2F, 0xFD}) {
		t.Fatalf("the new object is not a zstd frame at %q (%v)", compressed, err)
	}

	// The file changes once more, and the job stops compressing.
	job.Compress = false
	writeFileAt(t, filepath.Join(src, "b.txt"), words+" iota kappa\n", t3)
	run(t, job)

	// Every version restores, whole, on its own: raw objects and zstd
	// frames alike.
	for _, snap := range mustList(t, job.Repo()) {
		full := mustLoad(t, job.Repo(), snap.ID)
		where := filepath.Join(t.TempDir(), "回来")
		targets := []string{where}
		res, err := Restore(context.Background(), full, job.Repo(), targets, &RestoreOptions{})
		if err != nil {
			t.Fatalf("restoring %s: %v", snap.ID, err)
		}
		var files int
		for _, e := range full.Entries {
			if e.Type == model.File {
				files++
			}
		}
		if res.Files != int64(files) {
			t.Errorf("restoring %s: %d files of %d came", snap.ID, res.Files, files)
		}
		for _, e := range full.Entries {
			if e.Type != model.File {
				continue
			}
			data, err := os.ReadFile(model.Under(targets, e))
			if err != nil {
				t.Errorf("restoring %s: %s did not come back: %v", snap.ID, e.Rel, err)
				continue
			}
			switch e.Rel {
			case "a.txt":
				if string(data) != words {
					t.Errorf("restoring %s: a.txt is %q", snap.ID, data)
				}
			case "b.txt":
				if !strings.Contains(string(data), "iota") {
					t.Errorf("restoring %s: b.txt is %q", snap.ID, data)
				}
			}
		}
	}

	// Clearing the space takes the compressed objects with the rest. The
	// newest version goes: it is the only one that holds its b.txt. The
	// objects were written "days ago", or the prune would keep a day's
	// writing for backups under way.
	snaps := mustList(t, job.Repo())
	if err := Delete(job.Repo(), snaps[len(snaps)-1].ID); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-pruneGrace).Add(-time.Hour)
	filepath.WalkDir(filepath.Join(job.Repo(), repo.ObjectsDir), func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			os.Chtimes(p, old, old)
		}
		return nil
	})
	res, err := Prune(job.Repo())
	if err != nil || res.Removed == 0 {
		t.Fatalf("prune: %+v, %v", res, err)
	}
	for _, snap := range mustList(t, job.Repo()) {
		full := mustLoad(t, job.Repo(), snap.ID)
		for _, e := range full.Entries {
			if e.Type == model.File {
				if _, err := openObject(job.Repo(), e.Hash); err != nil {
					t.Errorf("a kept object went missing: %v", err)
				}
			}
		}
	}
}

func mustLoad(t *testing.T, dir, id string) *model.Snapshot {
	t.Helper()
	snap, err := repo.Load(dir, id)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}
