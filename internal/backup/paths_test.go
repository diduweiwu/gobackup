package backup

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"ibackup/internal/backup/model"
)

// setHome points the user's home at a folder, as each computer has its own.
func setHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}

func TestHomePathsFoldAndUnfold(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	outside := filepath.Join(t.TempDir(), "elsewhere")
	join := filepath.Join
	for _, c := range []struct{ path, want string }{
		{join(home, "docs", "a.txt"), "~/docs/a.txt"},
		{home, "~"},
		{join(home+"x", "a.txt"), join(home + "x", "a.txt")}, // a name that starts like home
		{outside, outside},
	} {
		if got := model.HomePath(c.path); got != c.want {
			t.Errorf("HomePath(%q) = %q, want %q", c.path, got, c.want)
		}
		if got := model.ExpandHome(c.want); got != c.path {
			t.Errorf("ExpandHome(%q) = %q, want %q", c.want, got, c.path)
		}
	}
	// A path of another user, as one written on another computer, is left
	// as it is, and still unfolds to the home of this one.
	if got := model.ExpandHome("~other/docs"); got != "~other/docs" {
		t.Errorf("another user's home: %q", got)
	}
}

// A source below the home is stored below "~": on another computer, whose
// user has another name, the backup is read there all the same, and a
// restore goes back into the home of that computer.
func TestAHomeSourceIsCarriedToAnotherHome(t *testing.T) {
	oldHome := t.TempDir()
	setHome(t, oldHome)
	src := filepath.Join(oldHome, "docs", "项目")
	writeFileAt(t, filepath.Join(src, "a.txt"), "alpha\n", t1)
	dest := filepath.Join(t.TempDir(), "盘")
	os.MkdirAll(dest, 0o755)
	// As the app stores it: below "~".
	job := &model.Job{ID: "job1", Dest: dest, Sources: []model.Source{{Path: "~/docs/项目"}}}
	if snap, _ := run(t, job); snap.Files != 1 {
		t.Fatalf("%d files in the snapshot", snap.Files)
	}
	if job.Sources[0].Path[0] == filepath.Separator {
		t.Errorf("the source was stored as %q", job.Sources[0].Path)
	}
	if snap := mustList(t, job.Repo())[0]; snap.Sources[0].Path != "~/docs/项目" {
		t.Errorf("the snapshot says %q", snap.Sources[0].Path)
	}

	// Another computer: another home, empty, whose docs folder is there.
	// The folder itself is not: the restore makes it again.
	newHome := t.TempDir()
	setHome(t, newHome)
	os.MkdirAll(filepath.Join(newHome, "docs"), 0o755)
	snap := mustLoad(t, job.Repo(), mustList(t, job.Repo())[0].ID)
	targets := PlanTargets(snap)
	if targets[0].Status != TargetCreate || targets[0].Target != filepath.Join(newHome, "docs", "项目") {
		t.Fatalf("planned %+v", targets[0])
	}
	res, err := Restore(context.Background(), snap, job.Repo(), targetPaths(targets), &RestoreOptions{})
	if err != nil || res.Files != 1 {
		t.Fatalf("restore: %+v, %v", res, err)
	}
	if read(t, filepath.Join(newHome, "docs", "项目", "a.txt")) != "alpha\n" {
		t.Error("the file did not come back in the new home")
	}
	// Once it is there, a restore goes back where it is.
	if targets := PlanTargets(snap); targets[0].Status != TargetOK {
		t.Errorf("the folder is in the new home: %+v", targets[0])
	}
	// Where the folder is gone entirely, it is makeable in the home again.
	if err := os.RemoveAll(filepath.Join(newHome, "docs", "项目")); err != nil {
		t.Fatal(err)
	}
	if targets := PlanTargets(snap); targets[0].Status != TargetCreate {
		t.Errorf("a missing folder in the new home: %+v", targets[0])
	}
	if runtime.GOOS == "windows" {
		t.Skip("the rest makes a parent read-only, which Windows keeps")
	}
	// A home that is not there at all cannot be made: a place is asked for.
	noHome := filepath.Join(newHome, "no-such-home")
	if err := os.Chmod(newHome, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(newHome, 0o755)
	setHome(t, noHome)
	if targets := PlanTargets(snap); targets[0].Status != TargetMissing {
		t.Errorf("a home that is not there: %+v", targets[0])
	}
}
