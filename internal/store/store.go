// Package store keeps the app's own data in an SQLite database file: its
// backup lists, and the settings that are not about one list.
//
// The lists are read into memory when the app starts, and the view works on
// them there. Every change is written to the database at once, each as a
// transaction of its own, so the file on the disk is never half a change.
// The driver is in pure Go: the app builds for every system as before.
package store

import (
	"database/sql"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"ibackup/internal/backup/model"
)

// The appearances the app can have.
const (
	AppearanceSystem = "system"
	AppearanceLight  = "light"
	AppearanceDark   = "dark"
)

// Settings are the user's choices that are not about one job.
type Settings struct {
	// Appearance is AppearanceSystem, AppearanceLight or AppearanceDark.
	Appearance string `json:"appearance"`
}

// Store is the app's database, read into memory. Its methods run on the main
// thread, as the view does, except Export, which reads the database file
// for another goroutine.
type Store struct {
	db   *sql.DB
	path string
	// jobs are in the order the sidebar shows them. They are the objects
	// the view edits: their pointers stay the same from one frame to the next.
	jobs     []*model.Job
	settings Settings
}

// Open reads the database at path, making it when there is none. The first
// time it opens one on a computer where the lists were kept in a JSON file,
// it moves what that file holds into the database.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := open(path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, path: path}
	if err := create(db); err != nil {
		db.Close()
		return nil, err
	}
	if empty, err := holdsNoJobs(db); err != nil {
		db.Close()
		return nil, err
	} else if empty {
		if err := s.takeLegacy(legacyPath(path)); err != nil {
			db.Close()
			return nil, err
		}
	}
	if err := s.load(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database. The app calls it when it quits; a process that
// ends without it loses nothing that was written.
func (s *Store) Close() error { return s.db.Close() }

// Path is where the database is.
func (s *Store) Path() string { return s.path }

// Jobs returns the backup lists in the order the sidebar shows them.
func (s *Store) Jobs() []*model.Job { return s.jobs }

// Job returns the job of that id, or nil.
func (s *Store) Job(id string) *model.Job {
	for _, j := range s.jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}

// Settings returns the settings.
func (s *Store) Settings() Settings { return s.settings }

// Put adds a job, or replaces the one with its ID where it is, and writes
// it to the database. The job becomes the store's: the view edits it.
func (s *Store) Put(job *model.Job) error {
	if err := writeJob(s.db, job); err != nil {
		return err
	}
	for i, j := range s.jobs {
		if j.ID == job.ID {
			s.jobs[i] = job
			return nil
		}
	}
	s.jobs = append(s.jobs, job)
	return nil
}

// Remove takes a job out of the lists and the database.
func (s *Store) Remove(id string) error {
	if _, err := s.db.Exec(`DELETE FROM jobs WHERE id = ?`, id); err != nil {
		return err
	}
	for i, j := range s.jobs {
		if j.ID == id {
			s.jobs = append(s.jobs[:i], s.jobs[i+1:]...)
			break
		}
	}
	return nil
}

// SetAppearance sets the appearance, and writes it.
func (s *Store) SetAppearance(appearance string) error {
	if _, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES ('appearance', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, appearance); err != nil {
		return err
	}
	s.settings.Appearance = appearance
	return nil
}

// load reads what the database holds into memory.
func (s *Store) load() error {
	jobs, err := readJobs(s.db)
	if err != nil {
		return err
	}
	appearance, err := readSetting(s.db, "appearance")
	if err != nil {
		return err
	}
	if appearance == "" {
		appearance = AppearanceSystem
	}
	s.jobs, s.settings = jobs, Settings{Appearance: appearance}
	return nil
}
