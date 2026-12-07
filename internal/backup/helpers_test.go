package backup

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"ibackup/internal/backup/model"
	"ibackup/internal/backup/repo"
)

var (
	t1 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	t2 = t1.Add(time.Hour)
	t3 = t1.Add(2 * time.Hour)
)

func writeFileAt(t *testing.T, path, content string, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func objects(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	filepath.WalkDir(filepath.Join(dir, repo.ObjectsDir), func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			names = append(names, filepath.Base(p))
		}
		return nil
	})
	return names
}

// project makes a job with two sources: a folder with a file, a folder, an
// empty folder and a link, and a file whose content the first file shares.
func project(t *testing.T) (job *model.Job, src, note string) {
	t.Helper()
	root := t.TempDir()
	src = filepath.Join(root, "src", "Projects")
	note = filepath.Join(root, "notes.txt")
	writeFileAt(t, filepath.Join(src, "a.txt"), "alpha", t1)
	writeFileAt(t, filepath.Join(src, "sub", "b.txt"), "beta", t1)
	if err := os.Mkdir(filepath.Join(src, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFileAt(t, note, "alpha", t1)
	if runtime.GOOS != "windows" {
		if err := os.Symlink("a.txt", filepath.Join(src, "link")); err != nil {
			t.Fatal(err)
		}
	}
	job = &model.Job{ID: "job1", Name: "工作", Dest: filepath.Join(root, "disk", "backups"),
		Sources: []model.Source{{Path: src}, {Path: note}}}
	// The folder on the backup disk is there before the first backup: the
	// user chose it. The package makes what is below it.
	if err := os.MkdirAll(job.Dest, 0o755); err != nil {
		t.Fatal(err)
	}
	return job, src, note
}

func run(t *testing.T, job *model.Job) (*model.Snapshot, []model.Warning) {
	t.Helper()
	snap, warnings, err := Backup(context.Background(), job, nil)
	if err != nil {
		t.Fatalf("backup: %v", err)
	}
	return snap, warnings
}

func mustList(t *testing.T, dir string) []*model.Snapshot {
	t.Helper()
	snaps, err := repo.List(dir)
	if err != nil {
		t.Fatal(err)
	}
	return snaps
}

func targetPaths(targets []Target) []string {
	paths := make([]string, len(targets))
	for i, t := range targets {
		paths[i] = t.Target
	}
	return paths
}
