package model

import (
	"path/filepath"
	"testing"
)

func TestNewID(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		id := NewID()
		if len(id) != 12 {
			t.Fatalf("an ID is %q, want 12 hexadecimal characters", id)
		}
		if seen[id] {
			t.Fatalf("the ID %s came twice", id)
		}
		seen[id] = true
	}
}

func TestRepoAndUnder(t *testing.T) {
	job := &Job{ID: "abc", Dest: "/Volumes/Disk/Backups"}
	if job.Repo() != filepath.Join(job.Dest, "iBackup", job.ID) {
		t.Errorf("the repo of the job is %s", job.Repo())
	}
	// An entry is below the root of its own source, by its path with slashes.
	under := Under([]string{"/a", "/b"}, Entry{Src: 1, Rel: "sub/file.txt"})
	if under != filepath.Join("/b", "sub", "file.txt") {
		t.Errorf("an entry is at %s", under)
	}
	if got := Under([]string{"/a"}, Entry{Src: 0}); got != "/a" {
		t.Errorf("the source itself is at %s, want its own path", got)
	}
	if (Entry{Src: 1, Rel: "a"}).Key() == (Entry{Src: 1, Rel: "b"}).Key() || (Entry{Src: 0, Rel: "a"}).Key() == (Entry{Src: 1, Rel: "a"}).Key() {
		t.Error("two entries share a key")
	}
}
