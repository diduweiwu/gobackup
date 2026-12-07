package store

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"ibackup/internal/backup/model"
)

// legacyPath is where the app kept its lists before it had a database:
// the same name, with .json.
func legacyPath(path string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + ".json"
}

// legacyData is what that file held.
type legacyData struct {
	Version  int          `json:"version"`
	Jobs     []*model.Job `json:"jobs"`
	Settings Settings     `json:"settings"`
}

// takeLegacy moves what the JSON file at path holds into the database. A
// file that cannot be read is kept beside the database, as it was: it may
// be the only copy of the user's backup lists. Once moved, the file is
// renamed, so that nothing is taken from it twice.
func (s *Store) takeLegacy(path string) error {
	if filepath.Clean(path) == filepath.Clean(s.path) {
		return nil // the database itself is named as the old file was
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var old legacyData
	if json.Unmarshal(data, &old) != nil {
		return os.Rename(path, path+".broken")
	}
	err = inTransaction(s.db, func(tx *sql.Tx) error {
		for _, job := range old.Jobs {
			if job.ID == "" {
				continue
			}
			if err := writeJobIn(tx, job); err != nil {
				return err
			}
		}
		if old.Settings.Appearance != "" {
			_, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('appearance', ?)
				ON CONFLICT(key) DO UPDATE SET value = excluded.value`, old.Settings.Appearance)
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	return os.Rename(path, path+".migrated")
}
