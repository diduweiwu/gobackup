package backup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"ibackup/internal/backup/model"
)

func TestFindJobsAndDeleteData(t *testing.T) {
	job, _, _ := project(t)
	run(t, job)
	disk := filepath.Dir(job.Dest)

	// Another computer finds the job on the disk, wherever the folder is.
	found, err := FindJobs(disk)
	if err != nil || len(found) != 1 || found[0].ID != job.ID || found[0].Dest != job.Dest || len(found[0].Sources) != 2 {
		t.Errorf("FindJobs: %v, %v", found, err)
	}
	if found, _ := FindJobs(job.Dest); len(found) != 1 {
		t.Errorf("FindJobs in the backup folder itself: %d, want 1", len(found))
	}

	// Deleting data refuses what is not the job's own folder.
	wrong := &model.Job{ID: job.ID, Dest: t.TempDir()}
	if err := DeleteData(wrong); err == nil {
		t.Error("DeleteData removed a folder that is not a dir")
	}
	if err := DeleteData(&model.Job{ID: "../elsewhere", Dest: disk}); err == nil {
		t.Error("DeleteData took an id that leaves the backup folder")
	}
	if err := DeleteData(job); err != nil {
		t.Fatalf("DeleteData: %v", err)
	}
	if _, err := os.Stat(job.Repo()); !errors.Is(err, os.ErrNotExist) {
		t.Error("the dir is still there")
	}
}
