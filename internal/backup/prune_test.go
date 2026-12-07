package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"ibackup/internal/backup/repo"
)

func TestPruneTakesWhatNoSnapshotHolds(t *testing.T) {
	job, src, _ := project(t)
	dir := job.Repo()
	run(t, job)
	writeFileAt(t, filepath.Join(src, "a.txt"), "another content", t2)
	second, _ := run(t, job)
	if got := objects(t, dir); len(got) != 3 {
		t.Fatalf("objects %v, want 3", got)
	}
	if err := Delete(dir, second.ID); err != nil {
		t.Fatal(err)
	}
	// What was written today stays: a backup may be naming it.
	if res, _ := Prune(dir); res.Removed != 0 {
		t.Errorf("Prune took %d objects written today", res.Removed)
	}
	old := time.Now().Add(-2 * pruneGrace)
	for _, o := range objects(t, dir) {
		os.Chtimes(repo.ObjectPath(dir, o), old, old)
	}
	res, err := Prune(dir)
	if err != nil || res.Removed != 1 || res.Freed != int64(len("another content")) {
		t.Errorf("Prune: %+v, %v; want the content only the deleted snapshot held", res, err)
	}
	if got := objects(t, dir); len(got) != 2 {
		t.Errorf("objects after Prune: %v, want 2", got)
	}
	stats, err := MeasureRepo(dir)
	if err != nil || stats.Snapshots != 1 || stats.Objects != 2 || stats.Bytes != 9 {
		t.Errorf("MeasureRepo: %+v, %v", stats, err)
	}
}
