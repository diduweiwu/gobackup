// Package model has the words a backup is described in: a job and its
// sources, a snapshot and its entries. The other packages of the engine,
// and the app, pass these among them; the package depends on none of them.
package model

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// DirName is the folder the app makes in the folder the user chose, with a
// folder of its own for each job.
const DirName = "iBackup"

// Source is a file or a folder to back up, by the path it has on its computer.
type Source struct {
	Path string `json:"path"`
}

// Job is a backup list: what to back up, and where to keep it.
type Job struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Dest    string   `json:"dest"`
	Sources []Source `json:"sources"`
	// Compress says whether the job's backups are stored compressed on its
	// disk. Objects written before the choice changed keep how they were
	// written.
	Compress  bool      `json:"compress,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Repo returns the folder of the job on the backup disk.
func (j *Job) Repo() string { return RepoDir(ExpandHome(j.Dest), j.ID) }

// RepoDir is where the job id keeps its data under dest.
func RepoDir(dest, id string) string { return filepath.Join(dest, DirName, id) }

// NewID returns an identifier for a new job or snapshot.
func NewID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%012x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// Hostname is the name of the computer, as snapshots record it.
func Hostname() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "unknown"
	}
	return h
}
