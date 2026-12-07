package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"ibackup/internal/backup/model"
)

// looping is a job whose backup location is in what it backs up, and the
// folder it backs up.
func looping(t *testing.T) (*model.Job, string) {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "项目")
	writeFileAt(t, filepath.Join(src, "a.txt"), "alpha", t1)
	dest := filepath.Join(src, "备份")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	return &model.Job{ID: "job1", Name: "工作", Dest: dest, Sources: []model.Source{{Path: src}}}, src
}

// A backup must not read its own files, larger each time: a job whose
// location is in what it backs up is refused, and writes nothing.
func TestABackupIsRefusedWhenItsLocationIsInWhatItBacksUp(t *testing.T) {
	job, src := looping(t)
	_, _, err := Backup(context.Background(), job, nil)
	var overlap *OverlapError
	if !errors.As(err, &overlap) {
		t.Fatalf("a backup inside what it backs up: %v", err)
	}
	if len(overlap.Overlaps) != 1 || overlap.Overlaps[0].Source.Path != src || !overlap.Overlaps[0].Holds {
		t.Errorf("what overlaps: %+v", overlap.Overlaps)
	}
	if want := "备份位置和备份内容有冲突:备份位置在要备份的「" + src + "」里面"; err.Error() != want {
		t.Errorf("said %q, want %q", err, want)
	}
	if _, err := os.Stat(filepath.Join(job.Dest, model.DirName)); !os.IsNotExist(err) {
		t.Errorf("the refused backup wrote into the location (%v)", err)
	}

	// Somewhere else, the same job backs up.
	job.Dest = filepath.Join(filepath.Dir(src), "disk")
	if err := os.MkdirAll(job.Dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if snap, _ := run(t, job); snap.Files != 1 {
		t.Errorf("%d files in the snapshot, want the one of the source", snap.Files)
	}
}

func TestWhatOverlapsByTheWrittenPaths(t *testing.T) {
	root := t.TempDir()
	join := filepath.Join
	repo := join("d", model.DirName, "j")
	for _, c := range []struct {
		name          string
		dest, path    string
		holds, inside bool
	}{
		{name: "the location is what is backed up", dest: join(root, "Docs"), path: join(root, "Docs"), holds: true},
		{name: "the location is below what is backed up", dest: join(root, "Docs", "backup"), path: join(root, "Docs"), holds: true},
		{name: "what is backed up is below the location", dest: root, path: join(root, "Docs")},
		{name: "a source is the repo", dest: join(root, "d"), path: join(root, repo), inside: true},
		{name: "a source is in the repo", dest: join(root, "d"), path: join(root, repo, "objects", "ab"), inside: true},
		{name: "a source is the folder of every job", dest: join(root, "d"), path: join(root, "d", model.DirName), holds: true},
		{name: "a source is another job's repo", dest: join(root, "d"), path: join(root, "d", model.DirName, "other")},
		{name: "a name that starts like the other", dest: join(root, "Docs"), path: join(root, "Documents")},
		{name: "a file beside what is backed up", dest: join(root, "Docs", "notes.txt", "backup"), path: join(root, "Docs", "notes.txt"), holds: true},
	} {
		holds, inside := OverlapsRepo(c.dest, "j", c.path)
		if holds != c.holds || inside != c.inside {
			t.Errorf("%s: holds %v, inside %v; want %v, %v", c.name, holds, inside, c.holds, c.inside)
		}
		job := &model.Job{ID: "j", Dest: c.dest, Sources: []model.Source{{Path: c.path}, {Path: join(root, "elsewhere")}}}
		if got := len(Overlaps(job)); (got == 1) != (c.holds || c.inside) {
			t.Errorf("%s: %d sources overlap, want %v", c.name, got, c.holds || c.inside)
		}
	}
	// Without a location nothing can overlap it.
	if holds, inside := OverlapsRepo("", "j", root); holds || inside {
		t.Errorf("without a location: %v, %v", holds, inside)
	}
	job := &model.Job{ID: "j", Sources: []model.Source{{Path: root}}}
	if overlaps := Overlaps(job); overlaps != nil {
		t.Errorf("without a location: %v", overlaps)
	}
}

// The disks of macOS and of Windows keep one spelling of a name, whatever
// its case: a location in another case than the folder is in it all the same.
func TestAnotherCaseIsTheSameFolderWhereDisksKeepOne(t *testing.T) {
	root := t.TempDir()
	holds, _ := OverlapsRepo(filepath.Join(root, "DOCS", "backup"), "j", filepath.Join(root, "docs"))
	if same := runtime.GOOS == "darwin" || runtime.GOOS == "ios" || runtime.GOOS == "windows"; holds != same {
		t.Errorf("%s: the folder holds the location by another case: %v, want %v", runtime.GOOS, holds, same)
	}
}

// A folder reached through a link is the folder it leads to. The paths as
// they are written do not show it; Backup looks at the disk, and is refused.
func TestALocationThroughALinkIsTheFolderItLeadsTo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("making a link needs a privilege on Windows")
	}
	root := t.TempDir()
	src := filepath.Join(root, "data", "项目")
	writeFileAt(t, filepath.Join(src, "a.txt"), "alpha", t1)
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(src, alias); err != nil {
		t.Fatal(err)
	}
	job := &model.Job{ID: "job1", Dest: filepath.Join(alias, "备份"), Sources: []model.Source{{Path: src}}}
	if err := os.MkdirAll(job.Dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if overlaps := Overlaps(job); len(overlaps) != 0 {
		t.Errorf("by the paths as written: %+v, want none", overlaps)
	}
	_, _, err := Backup(context.Background(), job, nil)
	var overlap *OverlapError
	if !errors.As(err, &overlap) {
		t.Fatalf("a backup inside what it backs up, through a link: %v", err)
	}
	if _, err := os.Stat(filepath.Join(job.Dest, model.DirName)); !os.IsNotExist(err) {
		t.Errorf("the refused backup wrote into the location (%v)", err)
	}
}
