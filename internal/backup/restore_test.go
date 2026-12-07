package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ibackup/internal/backup/model"
)

func TestRestoreAsksAboutFilesThatAreThere(t *testing.T) {
	job, src, _ := project(t)
	snap, _ := run(t, job)
	dir := job.Repo()
	paths := targetPaths(PlanTargets(snap))

	writeFileAt(t, filepath.Join(src, "a.txt"), "changed", t3)
	conflicts, same := CheckRestore(snap, paths)
	if len(conflicts) != 1 || same != 2 || conflicts[0].Target != filepath.Join(src, "a.txt") || conflicts[0].Blocked {
		t.Errorf("%+v, same %d; want a.txt conflicting and two the same", conflicts, same)
	}

	// Without a decision, what is there stays.
	res, _ := Restore(context.Background(), snap, dir, paths, nil)
	if res.Skipped != 3 || read(t, filepath.Join(src, "a.txt")) != "changed" {
		t.Errorf("without Overwrite: %+v, a.txt is %q", res, read(t, filepath.Join(src, "a.txt")))
	}

	// With one, the file gives way, and goes to the trash first.
	var trashed []string
	res, _ = Restore(context.Background(), snap, dir, paths, &RestoreOptions{
		Overwrite: func(string) bool { return true },
		Trash:     func(p string) error { trashed = append(trashed, p); return nil },
	})
	if res.Replaced != 1 || res.Trashed != 1 || read(t, filepath.Join(src, "a.txt")) != "alpha" || len(trashed) != 1 {
		t.Errorf("with Overwrite: %+v, trashed %v, a.txt is %q", res, trashed, read(t, filepath.Join(src, "a.txt")))
	}

	// A file kept by the user, though others are overwritten, stays.
	writeFileAt(t, filepath.Join(src, "sub", "b.txt"), "mine", t3)
	res, _ = Restore(context.Background(), snap, dir, paths, &RestoreOptions{
		Overwrite: func(p string) bool { return !strings.HasSuffix(p, "b.txt") },
	})
	if read(t, filepath.Join(src, "sub", "b.txt")) != "mine" || res.Skipped != 3 {
		t.Errorf("a file the user keeps was replaced: %+v, b.txt is %q", res, read(t, filepath.Join(src, "sub", "b.txt")))
	}

	// A trash that cannot take the file does not stop the restore.
	writeFileAt(t, filepath.Join(src, "sub", "b.txt"), "mine", t3)
	res, _ = Restore(context.Background(), snap, dir, paths, &RestoreOptions{
		Overwrite: func(string) bool { return true },
		Trash:     func(string) error { return errors.New("no trash on this disk") },
	})
	if read(t, filepath.Join(src, "sub", "b.txt")) != "beta" || res.TrashFails != 1 {
		t.Errorf("without a trash: %+v, b.txt is %q", res, read(t, filepath.Join(src, "sub", "b.txt")))
	}

	// A file that went bad without changing its size or time is written when asked.
	bad := filepath.Join(src, "a.txt")
	writeFileAt(t, bad, "alphA", t1)
	if _, same := CheckRestore(snap, paths); same != 3 {
		t.Errorf("a file that looks the same counts %d, want 3", same)
	}
	res, _ = Restore(context.Background(), snap, dir, paths, &RestoreOptions{Overwrite: func(string) bool { return true }, Rewrite: true})
	if read(t, bad) != "alpha" || res.Files != 3 {
		t.Errorf("Rewrite: %+v, a.txt is %q", res, read(t, bad))
	}
}

func TestRestoreSomewhereElse(t *testing.T) {
	job, src, _ := project(t)
	snap, _ := run(t, job)
	os.RemoveAll(src)

	// A source whose disk is gone has to be placed by hand.
	defer func(w func(string) bool) { writable = w }(writable)
	writable = func(string) bool { return false }
	ghost := filepath.Join(string(filepath.Separator), "no-such-disk", "Projects")
	snap.Sources = []model.Source{{Path: ghost}}
	targets := PlanTargets(snap)
	if targets[0].Status != TargetMissing || targets[0].Target != "" {
		t.Errorf("a path on a disk that is not there: %+v, want TargetMissing", targets[0])
	}
	// A missing file below a folder that is there can be made where it was.
	writable = func(string) bool { return true }
	targets = PlanTargets(snap)
	if targets[0].Status != TargetCreate || targets[0].Target != ghost {
		t.Errorf("a path below a folder there: %+v, want TargetCreate at %s", targets[0], ghost)
	}
	place := filepath.Join(t.TempDir(), "Restored")
	if got := Remap(ghost, place); got != filepath.Join(place, "Projects") {
		t.Errorf("Remap: %s", got)
	}
}

func TestRestoreToAChosenFolder(t *testing.T) {
	job, src, _ := project(t)
	snap, _ := run(t, job)
	place := filepath.Join(t.TempDir(), "Restored")
	paths := []string{Remap(src, place), snap.Sources[1].Path}
	res, err := Restore(context.Background(), snap, job.Repo(), paths, nil)
	if err != nil || res.Files != 2 {
		t.Fatalf("restore to a chosen folder: %v, %+v", err, res)
	}
	if read(t, filepath.Join(place, "Projects", "sub", "b.txt")) != "beta" {
		t.Error("the folder was not restored under the chosen one with its name")
	}
}
