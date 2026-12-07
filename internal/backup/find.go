package backup

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"ibackup/internal/backup/model"
	"ibackup/internal/backup/repo"
)

// FindJobs returns the jobs whose data is under dir, or in a folder below it
// up to three deep, as another computer finds them on a backup disk.
func FindJobs(dir string) ([]*model.Job, error) {
	var jobs []*model.Job
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // a folder that cannot be read is left out
		}
		if d.IsDir() {
			if d.Name() == repo.ObjectsDir || depth(dir, p) >= 4 {
				return fs.SkipDir
			}
			return nil
		}
		if d.Name() != repo.JobFile || !isRepoFolder(filepath.Dir(p)) {
			return nil
		}
		if j, ok := repo.ReadJobFile(p); ok {
			jobs = append(jobs, j)
		}
		return nil
	})
	return jobs, err
}

// isRepoFolder says whether a folder holds a job's data: it is one the app
// made, by its place in an iBackup folder, and it has objects.
func isRepoFolder(folder string) bool {
	return filepath.Base(filepath.Dir(folder)) == model.DirName && repo.HasObjects(folder)
}

// depth is how many folders below root p is.
func depth(root, p string) int {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." {
		return 0
	}
	return strings.Count(rel, string(filepath.Separator)) + 1
}

// DeleteData removes a job's repo from its disk. It refuses a folder that is
// not the repo of this job, whatever the job's paths say.
func DeleteData(job *model.Job) error {
	dir := job.Repo()
	if filepath.Base(filepath.Dir(dir)) != model.DirName || filepath.Base(dir) != job.ID {
		return fmt.Errorf("这不是 iBackup 的备份目录,没有删除: %s", dir)
	}
	onDisk, ok := repo.ReadJobFile(filepath.Join(dir, repo.JobFile))
	if !ok {
		return fmt.Errorf("这不是 iBackup 的备份目录,没有删除: %s", dir)
	}
	if onDisk.ID != job.ID {
		return fmt.Errorf("这个目录属于另一个任务,没有删除: %s", dir)
	}
	return os.RemoveAll(dir)
}
