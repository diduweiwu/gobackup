package backup

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ibackup/internal/backup/repo"
)

// Delete removes a snapshot's manifest from the repo. The objects only it
// held stay on the disk until Prune.
func Delete(dir, id string) error {
	err := os.Remove(repo.SnapshotPath(dir, id))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// PruneResult is what a Prune took away.
type PruneResult struct {
	Removed int
	Freed   int64
}

// pruneGrace is how old an object nobody holds must be before Prune takes
// it, so that a backup under way in another program keeps what it wrote.
const pruneGrace = 24 * time.Hour

// Prune deletes the objects that no snapshot holds, and that are a day old.
// A snapshot that cannot be read stops it: nothing is deleted then.
func Prune(dir string) (*PruneResult, error) {
	snaps, err := repo.List(dir)
	if err != nil {
		return nil, err
	}
	held := map[string]bool{}
	for _, s := range snaps {
		full, err := repo.Load(dir, s.ID)
		if err != nil {
			return nil, err
		}
		for _, e := range full.Entries {
			if e.Hash != "" {
				held[e.Hash] = true
			}
		}
	}
	res := &PruneResult{}
	before := time.Now().Add(-pruneGrace)
	objects := filepath.Join(dir, repo.ObjectsDir)
	shards, _ := os.ReadDir(objects)
	for _, shard := range shards {
		if !shard.IsDir() {
			continue
		}
		folder := filepath.Join(objects, shard.Name())
		names, err := os.ReadDir(folder)
		if err != nil {
			continue
		}
		empty := true
		for _, n := range names {
			// A compressed object carries its extension with the hash.
			name := strings.TrimSuffix(n.Name(), repo.CompressedExt)
			if n.IsDir() || held[name] {
				empty = false
				continue
			}
			p := filepath.Join(folder, n.Name())
			if info, err := n.Info(); err == nil && info.ModTime().After(before) {
				empty = false // written today: a backup may be naming it
				continue
			}
			if info, err := n.Info(); err == nil {
				res.Freed += info.Size()
			}
			if err := os.Remove(p); err == nil {
				res.Removed++
			} else {
				empty = false
			}
		}
		if empty {
			os.Remove(folder)
		}
	}
	return res, nil
}

// Stats is what a repo holds.
type Stats struct {
	Snapshots int
	Objects   int
	// Bytes is the size of the objects: what the repo takes on the disk.
	Bytes int64
}

// MeasureRepo counts what the repo holds, walking its objects.
func MeasureRepo(dir string) (Stats, error) {
	st := Stats{}
	snaps, err := repo.List(dir)
	if err != nil {
		return st, err
	}
	st.Snapshots = len(snaps)
	err = filepath.WalkDir(filepath.Join(dir, repo.ObjectsDir), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			st.Objects++
			if info, err := d.Info(); err == nil {
				st.Bytes += info.Size()
			}
		}
		return nil
	})
	return st, err
}
