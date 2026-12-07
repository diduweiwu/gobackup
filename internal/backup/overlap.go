package backup

import (
	"path/filepath"
	"strings"

	"ibackup/internal/backup/disk"
	"ibackup/internal/backup/model"
)

// Overlap is a source of a job that overlaps its repo: a backup would read
// the backup's own files, and write them into it again.
type Overlap struct {
	Source model.Source
	// Holds is true when the source holds the repo, as a folder the backup
	// location is in; false when the source is inside the repo.
	Holds bool
}

// String writes why it overlaps, as the app shows it.
func (o Overlap) String() string {
	if o.Holds {
		return "备份位置在要备份的「" + o.Source.Path + "」里面"
	}
	return "要备份的「" + o.Source.Path + "」是备份文件本身"
}

// Overlaps returns the sources of the job that overlap its repo, by the
// paths as they are written: the backup location in what is backed up, or
// the other way round. It reads nothing from the disk, so a view may ask
// of it as it builds; Backup looks once more, at the paths as they are.
func Overlaps(job *model.Job) []Overlap {
	var out []Overlap
	for _, src := range job.Sources {
		if holds, inside := OverlapsRepo(job.Dest, job.ID, src.Path); holds || inside {
			out = append(out, Overlap{Source: src, Holds: holds})
		}
	}
	return out
}

// OverlapsRepo says whether path overlaps the repo of the job id under
// dest: holds when path is a folder the repo is in, inside when path is
// the repo or below it. Paths stored below "~" are taken as the home of
// this computer's user.
func OverlapsRepo(dest, id, path string) (holds, inside bool) {
	dest = Expand(dest)
	path = Expand(path)
	if dest == "" {
		return false, false
	}
	repo := model.RepoDir(dest, id)
	inside = within(repo, path)
	return !inside && within(path, repo), inside
}

// Expand is model.ExpandHome: a stored path below "~" is the home of this
// computer's user.
func Expand(path string) string { return model.ExpandHome(path) }

// OverlapError is returned when a job's sources overlap its repo: a backup
// would copy the backup into itself, larger each time.
type OverlapError struct{ Overlaps []Overlap }

func (e *OverlapError) Error() string {
	reasons := make([]string, len(e.Overlaps))
	for i, o := range e.Overlaps {
		reasons[i] = o.String()
	}
	return "备份位置和备份内容有冲突:" + strings.Join(reasons, ";")
}

// overlapsOnDisk is Overlaps of the paths as they are on the disk, their
// links resolved: a folder reached through a link is the folder it leads
// to. It reads the disk, so it runs off the view, as Backup does.
func overlapsOnDisk(job *model.Job) []Overlap {
	var out []Overlap
	dest := real(job.Dest)
	for _, src := range job.Sources {
		if holds, inside := OverlapsRepo(dest, job.ID, real(src.Path)); holds || inside {
			out = append(out, Overlap{Source: src, Holds: holds})
		}
	}
	return out
}

// within says whether path is folder itself or below it, as the disks of
// this system tell names apart.
func within(folder, path string) bool {
	sep := string(filepath.Separator)
	folder, path = disk.FoldPath(filepath.Clean(folder)), disk.FoldPath(filepath.Clean(path))
	if strings.HasSuffix(folder, sep) { // the root of a disk holds everything on it
		return strings.HasPrefix(path, folder)
	}
	return strings.HasPrefix(path+sep, folder+sep)
}

// real is path as it is on the disk, its links resolved. What is not there
// yet, as a job's repo before its first backup, is its nearest folder that
// is, with the rest below it.
func real(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	dir, name := filepath.Split(path)
	if dir == "" || dir == path {
		return path // ".", or the root
	}
	return filepath.Join(real(dir), name)
}
