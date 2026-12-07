package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ibackup/internal/backup/disk"
	"ibackup/internal/backup/model"
)

// List returns the snapshots of the repo, oldest first, without their entries.
func List(repo string) ([]*model.Snapshot, error) {
	names, err := os.ReadDir(filepath.Join(repo, SnapshotsDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var ids []string
	for _, n := range names {
		if n.IsDir() || !strings.HasSuffix(n.Name(), ".json") {
			continue
		}
		ids = append(ids, strings.TrimSuffix(n.Name(), ".json"))
	}
	sort.Strings(ids)
	var snaps []*model.Snapshot
	for _, id := range ids {
		s, err := readHeader(SnapshotPath(repo, id))
		if err != nil {
			continue // a manifest being written, or one that cannot be read
		}
		snaps = append(snaps, s)
	}
	return snaps, nil
}

// Load reads a snapshot with its entries.
func Load(repo, id string) (*model.Snapshot, error) {
	b, err := os.ReadFile(SnapshotPath(repo, id))
	if err != nil {
		return nil, err
	}
	var s model.Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("无法读取备份记录 %s: %w", id, err)
	}
	return &s, nil
}

// Write writes a snapshot's manifest, whole or not at all.
func Write(repo string, snap *model.Snapshot) error {
	b, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	return disk.WriteFileAtomic(SnapshotPath(repo, snap.ID), b)
}

// readHeader reads a snapshot's header without its entries, which are last.
func readHeader(path string) (*model.Snapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	var s model.Snapshot
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		if err == nil {
			err = errors.New("not a manifest")
		}
		return nil, err
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := tok.(string)
		if key == "entries" {
			return &s, nil
		}
		var into any
		switch key {
		case "id":
			into = &s.ID
		case "time":
			into = &s.Time
		case "host":
			into = &s.Host
		case "platform":
			into = &s.Platform
		case "job_name":
			into = &s.JobName
		case "sources":
			into = &s.Sources
		case "files":
			into = &s.Files
		case "dirs":
			into = &s.Dirs
		case "size":
			into = &s.Size
		case "new_size":
			into = &s.NewSize
		case "duration":
			into = &s.Duration
		case "warnings":
			into = &s.Warnings
		default:
			into = new(json.RawMessage)
		}
		if err := dec.Decode(into); err != nil {
			return nil, err
		}
	}
	return &s, nil
}
