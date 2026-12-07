package store

import (
	"errors"
	"os"
	"path/filepath"
)

// ExportExt is the extension of an exported list: "list.ibackup". The file
// is an SQLite database.
const ExportExt = ".ibackup"

var (
	// ErrNotAList says a file is not one an Export wrote.
	ErrNotAList = errors.New("这不是 GoBackup 导出的备份列表")
	// ErrOwnFile says the file to export to is the database the app is using.
	ErrOwnFile = errors.New("不能覆盖正在使用的备份列表文件,请另选一个文件名")
)

// Export writes the backup lists to a new database at path, for another
// computer to import: the jobs, and not this computer's settings. The file
// at path is either what it was or the whole of what was exported.
func (s *Store) Export(path string) error {
	if same, _ := filepath.Rel(s.path, path); same == "." {
		return ErrOwnFile
	}
	// From the database, not from memory: the view may be editing a job.
	jobs, err := readJobs(s.db)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	os.Remove(tmp)
	db, err := open(tmp)
	if err != nil {
		return err
	}
	err = create(db)
	for _, job := range jobs {
		if err == nil {
			err = writeJob(db, job)
		}
	}
	if closeErr := db.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// Import adds to the lists the jobs in the file at path, which an Export
// wrote. A job that is already there, by its ID, stays as it is. It returns
// how many came, and how many were already there.
func (s *Store) Import(path string) (added, there int, err error) {
	db, err := open(path, "mode=ro")
	if err != nil {
		return 0, 0, err
	}
	defer db.Close()
	// A file that is not a database, or one another app made, fails here.
	var app string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key = 'app'`).Scan(&app); err != nil || app != appTag {
		return 0, 0, ErrNotAList
	}
	jobs, err := readJobs(db)
	if err != nil {
		return 0, 0, err
	}
	for _, job := range jobs {
		if s.Job(job.ID) != nil {
			there++
			continue
		}
		if err := s.Put(job); err != nil {
			return added, there, err
		}
		added++
	}
	return added, there, nil
}
