package repo

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"ibackup/internal/backup/model"
)

func TestObjectsAreStagedAndKeptOnce(t *testing.T) {
	root := t.TempDir()
	dir := model.RepoDir(root, "job1")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	staging, err := ResetStaging(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Whatever a backup that did not finish left is gone.
	if err := os.WriteFile(filepath.Join(staging, "in-left"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if staging, err = ResetStaging(dir); err != nil {
		t.Fatal(err)
	}
	if names, _ := os.ReadDir(staging); len(names) != 0 {
		t.Errorf("staging still has %v", names)
	}

	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	var e model.Entry
	s, err := Stage(dir, path, &e, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Hash) != 64 || e.Size != 5 || e.ModTime == 0 || s.final != ObjectPath(dir, e.Hash) {
		t.Errorf("staged %+v as %+v", e, s)
	}
	// Nothing is named until what was staged reached the disk.
	if _, err := os.Stat(ObjectPath(dir, e.Hash)); !os.IsNotExist(err) {
		t.Error("the object is in place before Commit")
	}
	if err := Commit(dir, []Staged{s}); err != nil {
		t.Fatal(err)
	}
	if read(t, ObjectPath(dir, e.Hash)) != "alpha" {
		t.Error("the object is not where its hash says")
	}
	// The same content again is staged, and its copy dropped at Commit.
	var again model.Entry
	s, err = Stage(dir, path, &again, false)
	if err != nil || again.Hash != e.Hash {
		t.Fatalf("the same content hashed differently: %v, %+v", err, again)
	}
	if err := Commit(dir, []Staged{s}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.tmp); !os.IsNotExist(err) {
		t.Error("the second copy stayed in staging")
	}
}

// A file staged compressed lands at its hash with the extension, holds the
// same content once decompressed, and its hash and size are of the content
// as it is.
func TestObjectsCanBeStagedCompressed(t *testing.T) {
	root := t.TempDir()
	dir := model.RepoDir(root, "job1")
	if _, err := ResetStaging(dir); err != nil {
		t.Fatal(err)
	}
	content := "alpha alpha alpha alpha alpha alpha alpha alpha"
	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	var e model.Entry
	s, err := Stage(dir, path, &e, true)
	if err != nil {
		t.Fatal(err)
	}
	if s.final != ObjectPath(dir, e.Hash)+CompressedExt {
		t.Errorf("the compressed object is named %q", s.final)
	}
	if e.Size != int64(len(content)) {
		t.Errorf("the size is of the compressed frame: %d", e.Size)
	}
	if err := Commit(dir, []Staged{s}); err != nil {
		t.Fatal(err)
	}
	stored, err := os.Open(s.final)
	if err != nil {
		t.Fatal(err)
	}
	defer stored.Close()
	zr, err := zstd.NewReader(stored)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	back, err := io.ReadAll(zr)
	if err != nil || string(back) != content {
		t.Errorf("the compressed object holds %q (%v)", back, err)
	}
}

func TestSnapshotsAreWrittenAndReadBack(t *testing.T) {
	dir := model.RepoDir(t.TempDir(), "job1")
	if Exists(dir) {
		t.Error("an empty folder says it is a repo")
	}
	snap := &model.Snapshot{ID: "20260102T030405.000000000-abcd", Time: time.Now(), Files: 1,
		Entries: []model.Entry{{Type: model.File, Rel: "a.txt", Size: 5, Hash: "h"}}}
	if err := Write(dir, snap); err != nil {
		t.Fatal(err)
	}
	list, err := List(dir)
	if err != nil || len(list) != 1 || list[0].ID != snap.ID || list[0].Entries != nil {
		t.Errorf("List: %+v, %v; want the header alone", list, err)
	}
	full, err := Load(dir, snap.ID)
	if err != nil || len(full.Entries) != 1 || !full.Time.Equal(snap.Time) {
		t.Errorf("Load: %+v, %v", full, err)
	}
	// A manifest that is not one is left out of the list, not an error.
	if err := os.WriteFile(SnapshotPath(dir, "broken"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if list, err := List(dir); err != nil || len(list) != 1 {
		t.Errorf("List with a broken manifest: %+v, %v", list, err)
	}
	if _, err := Load(dir, "broken"); err == nil {
		t.Error("a broken manifest loads")
	}
}

func TestJobFileRoundTrip(t *testing.T) {
	root := t.TempDir()
	job := &model.Job{ID: "job1", Name: "工作", Dest: root,
		Sources: []model.Source{{Path: "/Users/me/Documents/项目"}}, CreatedAt: time.Now()}
	if err := WriteJobFile(job); err != nil {
		t.Fatal(err)
	}
	if !Exists(job.Repo()) {
		t.Error("the repo does not say it exists once it has a job.json")
	}
	got, ok := ReadJobFile(filepath.Join(job.Repo(), JobFile))
	if !ok || got.ID != job.ID || got.Name != job.Name || got.Dest != root || len(got.Sources) != 1 || got.Sources[0].Path != job.Sources[0].Path {
		t.Errorf("read back %+v, %v", got, ok)
	}
	// Any other file with that name is refused.
	other := filepath.Join(t.TempDir(), JobFile)
	os.WriteFile(other, []byte(`{"app":"someone-else","id":"x"}`), 0o644)
	if j, ok := ReadJobFile(other); ok || j != nil {
		t.Errorf("another app's file reads as %+v, %v", j, ok)
	}
	os.WriteFile(other, []byte(`{"app":"ibackup"}`), 0o644)
	if j, ok := ReadJobFile(other); ok || j != nil {
		t.Errorf("a file without an id reads as %+v, %v", j, ok)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
