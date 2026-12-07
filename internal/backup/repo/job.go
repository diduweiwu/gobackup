package repo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"ibackup/internal/backup/disk"
	"ibackup/internal/backup/model"
)

// appTag tells a job.json of this app from any other file.
const appTag = "ibackup"

// jobOnDisk is job.json: the job as it was at the last backup.
type jobOnDisk struct {
	App       string         `json:"app"`
	Version   int            `json:"version"`
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Sources   []model.Source `json:"sources"`
	Host      string         `json:"host"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// WriteJobFile writes the job's description into its repo.
func WriteJobFile(j *model.Job) error {
	data, err := json.MarshalIndent(jobOnDisk{
		App: appTag, Version: FormatVersion, ID: j.ID, Name: j.Name,
		Sources: j.Sources, Host: model.Hostname(), UpdatedAt: time.Now(),
	}, "", "  ")
	if err != nil {
		return err
	}
	return disk.WriteFileAtomic(filepath.Join(j.Repo(), JobFile), data)
}

// ReadJobFile reads the job.json at path. It says false when the file is not
// one of this app's. The job's destination is the folder the repo was made
// in, two above the file.
func ReadJobFile(path string) (*model.Job, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var data jobOnDisk
	if json.Unmarshal(b, &data) != nil || data.App != appTag || data.ID == "" {
		return nil, false
	}
	repo := filepath.Dir(path)
	return &model.Job{
		ID: data.ID, Name: data.Name, Dest: filepath.Dir(filepath.Dir(repo)),
		Sources: data.Sources, CreatedAt: data.UpdatedAt,
	}, true
}
