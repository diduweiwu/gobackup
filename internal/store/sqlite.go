package store

import (
	"context"
	"database/sql"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ibackup/internal/backup/model"
)

// The tables of the database, each statement on its own.
var schema = []string{
	`CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS jobs (
		id         TEXT PRIMARY KEY,
		seq        INTEGER NOT NULL, -- the order of the sidebar
		name       TEXT NOT NULL,
		dest       TEXT NOT NULL,
		compress   INTEGER NOT NULL DEFAULT 0, -- the job writes zstd-compressed
		created_at TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS sources (
		job_id   TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		path     TEXT NOT NULL,
		PRIMARY KEY (job_id, position))`,
	`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
}

// appTag and schemaVersion are what meta says of the database.
const (
	appTag        = "ibackup"
	schemaVersion = 2
)

// migrations takes a database of the schema before n to the schema of n:
// migrations[0] takes one of the version 1 to the version 2.
var migrations = [][]string{
	{`ALTER TABLE jobs ADD COLUMN compress INTEGER NOT NULL DEFAULT 0`},
}

// migrate takes a database of an older schema to the one the app writes.
// A database that has no version of its own is one just made.
func migrate(db *sql.DB) error {
	var told string
	err := db.QueryRow(`SELECT value FROM meta WHERE key = 'schema'`).Scan(&told)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	at, err := strconv.Atoi(told)
	if err != nil || at < 1 || at > schemaVersion {
		return nil // one of another app, or one this app cannot step forward
	}
	for ; at < schemaVersion; at++ {
		for _, stmt := range migrations[at-1] {
			if _, err := db.Exec(stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

// dsn is what the driver is told: where the file is, as a URI so that any
// character of a path goes, and how to behave. params are SQLite's own, as
// "mode=ro".
func dsn(path string, params ...string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") { // C:/… on Windows
		p = "/" + p
	}
	all := append([]string{"_pragma=busy_timeout(5000)", "_pragma=foreign_keys(1)"}, params...)
	return (&url.URL{Scheme: "file", Path: p}).String() + "?" + strings.Join(all, "&")
}

// open opens the database at path with the tables of the app in it.
func open(path string, params ...string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dsn(path, params...))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// create makes the tables, and says whose database it is, of which schema.
func create(db *sql.DB) error {
	for _, stmt := range schema {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	// A database of an older schema steps forward before it is stamped
	// with the version this app writes.
	if err := migrate(db); err != nil {
		return err
	}
	_, err := db.Exec(`INSERT INTO meta (key, value) VALUES ('app', ?), ('schema', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, appTag, strconv.Itoa(schemaVersion))
	return err
}

// holdsNoJobs says whether the database has no job: one just made, where
// what an older file of the app holds can go.
func holdsNoJobs(db *sql.DB) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT count(*) FROM jobs`).Scan(&n)
	return n == 0, err
}

// inTransaction runs fn in a transaction of its own, and commits it.
func inTransaction(db *sql.DB, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// writeJob stores the job, with its sources, in a transaction of its own.
func writeJob(db *sql.DB, job *model.Job) error {
	return inTransaction(db, func(tx *sql.Tx) error { return writeJobIn(tx, job) })
}

// writeJobIn stores the job in a transaction: where it was in the order of
// the sidebar if it was there, last if it is new.
func writeJobIn(tx *sql.Tx, job *model.Job) error {
	if _, err := tx.Exec(`INSERT INTO jobs (id, seq, name, dest, compress, created_at)
		VALUES (?, (SELECT COALESCE(MAX(seq), 0) + 1 FROM jobs), ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name, dest = excluded.dest,
			compress = excluded.compress, created_at = excluded.created_at`,
		job.ID, job.Name, job.Dest, job.Compress, timeToText(job.CreatedAt)); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM sources WHERE job_id = ?`, job.ID); err != nil {
		return err
	}
	for i, src := range job.Sources {
		if _, err := tx.Exec(`INSERT INTO sources (job_id, position, path) VALUES (?, ?, ?)`, job.ID, i, src.Path); err != nil {
			return err
		}
	}
	return nil
}

// readJobs returns what the database holds, in the order of the sidebar.
func readJobs(db *sql.DB) ([]*model.Job, error) {
	rows, err := db.Query(`SELECT id, name, dest, compress, created_at FROM jobs ORDER BY seq`)
	if err != nil {
		// A list an older app exported has no column for compressing: its
		// jobs compress nothing.
		if strings.Contains(err.Error(), "no such column") {
			return readJobsOf(db, false)
		}
		return nil, err
	}
	defer rows.Close()
	var jobs []*model.Job
	for rows.Next() {
		j := &model.Job{}
		var created string
		var compress int
		if err := rows.Scan(&j.ID, &j.Name, &j.Dest, &compress, &created); err != nil {
			return nil, err
		}
		j.Compress = compress != 0
		j.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		jobs = append(jobs, j)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return withSources(db, jobs)
}

// readJobsOf reads the jobs of a schema: withCompress says whether the
// jobs table has the column.
func readJobsOf(db *sql.DB, withCompress bool) ([]*model.Job, error) {
	query := `SELECT id, name, dest, created_at FROM jobs ORDER BY seq`
	if withCompress {
		query = `SELECT id, name, dest, compress, created_at FROM jobs ORDER BY seq`
	}
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []*model.Job
	for rows.Next() {
		j := &model.Job{}
		var created string
		if err := rows.Scan(&j.ID, &j.Name, &j.Dest, &created); err != nil {
			return nil, err
		}
		j.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		jobs = append(jobs, j)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return withSources(db, jobs)
}

// withSources reads the sources of each job.
func withSources(db *sql.DB, jobs []*model.Job) ([]*model.Job, error) {
	for _, j := range jobs {
		srcs, err := db.Query(`SELECT path FROM sources WHERE job_id = ? ORDER BY position`, j.ID)
		if err != nil {
			return nil, err
		}
		for srcs.Next() {
			var path string
			if err := srcs.Scan(&path); err != nil {
				srcs.Close()
				return nil, err
			}
			j.Sources = append(j.Sources, model.Source{Path: path})
		}
		if err := srcs.Err(); err != nil {
			srcs.Close()
			return nil, err
		}
		srcs.Close()
	}
	return jobs, nil
}

// readSetting returns a setting, or "" when it was never set.
func readSetting(db *sql.DB, key string) (string, error) {
	var value string
	err := db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return value, err
}

// timeToText writes a time as the database keeps it, in UTC.
func timeToText(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
