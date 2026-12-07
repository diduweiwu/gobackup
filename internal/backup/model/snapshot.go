package model

import (
	"path/filepath"
	"strconv"
	"time"
)

// EntryType tells what an entry of a snapshot is.
type EntryType string

// The kinds of entries.
const (
	File    EntryType = "f"
	Dir     EntryType = "d"
	Symlink EntryType = "l"
)

// Entry is one file, folder or symbolic link of a snapshot.
type Entry struct {
	// Src is the index of the entry's source in Snapshot.Sources.
	Src int `json:"s"`
	// Rel is the entry's path below its source, with slashes; "" is the source itself.
	Rel  string    `json:"p"`
	Type EntryType `json:"t"`
	// Size is a file's size in bytes.
	Size int64 `json:"n,omitempty"`
	// ModTime is the modification time, in Unix nanoseconds.
	ModTime int64 `json:"m,omitempty"`
	// Mode is a file's or folder's permission bits.
	Mode uint32 `json:"o,omitempty"`
	// Hash is the SHA-256 of a file's content, which names its object.
	Hash string `json:"h,omitempty"`
	// Target is where a symbolic link points.
	Target string `json:"l,omitempty"`
}

// Time is the entry's modification time.
func (e Entry) Time() time.Time { return time.Unix(0, e.ModTime) }

// Key tells an entry from another by its source and its path below it.
func (e Entry) Key() string { return strconv.Itoa(e.Src) + "\x00" + e.Rel }

// Under is the path of the entry below the root given for its source: the
// source's own path, or the folder it is restored to.
func Under(roots []string, e Entry) string {
	root := roots[e.Src]
	if e.Rel == "" {
		return root
	}
	return filepath.Join(root, filepath.FromSlash(e.Rel))
}

// Snapshot is one backup: everything the sources held at a moment.
type Snapshot struct {
	ID       string    `json:"id"`
	Time     time.Time `json:"time"`
	Host     string    `json:"host"`
	Platform string    `json:"platform"`
	JobName  string    `json:"job_name"`
	// Sources are the sources as they were, with their original paths.
	Sources []Source `json:"sources"`
	Files   int      `json:"files"`
	Dirs    int      `json:"dirs"`
	// Size is the total size of the snapshot's files.
	Size int64 `json:"size"`
	// NewSize is what this backup wrote to objects, for files new or changed since the one before.
	NewSize int64 `json:"new_size"`
	// Duration is how long the backup took, in seconds.
	Duration float64 `json:"duration"`
	// Warnings counts the files it could not back up.
	Warnings int `json:"warnings"`
	// Entries are in the order the sources list them, each before what it holds.
	// The encoder writes them last: the repo's readHeader relies on it.
	Entries []Entry `json:"entries"`
}

// Warning is something that went wrong for one path while the rest went on.
type Warning struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (w Warning) String() string { return w.Path + ": " + w.Message }
