package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ibackup/internal/backup/model"
)

// A database the older app wrote, whose jobs have no compressing, opens,
// keeps its jobs, and steps forward: the next job to write carries the
// choice.
func TestAnOlderDatabaseStepsForward(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.db")
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE jobs (id TEXT PRIMARY KEY, seq INTEGER NOT NULL, name TEXT NOT NULL,
			dest TEXT NOT NULL, created_at TEXT NOT NULL)`,
		`CREATE TABLE sources (job_id TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
			position INTEGER NOT NULL, path TEXT NOT NULL, PRIMARY KEY (job_id, position))`,
		`INSERT INTO meta VALUES ('app', 'ibackup'), ('schema', '1')`,
		`INSERT INTO jobs (id, seq, name, dest, created_at)
			VALUES ('j1', 1, '工作', '/somewhere', '2026-01-02T03:04:05Z')`,
		`INSERT INTO sources VALUES ('j1', 0, '~/docs')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	st := openIt(t, path)
	if len(st.Jobs()) != 1 || st.Jobs()[0].Name != "工作" || len(st.Jobs()[0].Sources) != 1 || st.Jobs()[0].Compress {
		t.Fatalf("what it holds: %+v", st.Jobs())
	}
	job := st.Jobs()[0]
	job.Compress = true
	if err := st.Put(job); err != nil {
		t.Fatal(err)
	}
	st.Close()
	again := openIt(t, path)
	if len(again.Jobs()) != 1 || !again.Jobs()[0].Compress {
		t.Errorf("after stepping forward: %+v", again.Jobs())
	}
}

func job(id, name string, paths ...string) *model.Job {
	j := &model.Job{ID: id, Name: name, Dest: "/Volumes/Disk", CreatedAt: time.Date(2026, 12, 6, 10, 30, 0, 0, time.UTC)}
	for _, p := range paths {
		j.Sources = append(j.Sources, model.Source{Path: p})
	}
	return j
}

func openIt(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func sameJobs(t *testing.T, got []*model.Job, want ...*model.Job) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d jobs (%v), want %d", len(got), got, len(want))
	}
	for i := range want {
		a, b := got[i], want[i]
		if a.ID != b.ID || a.Name != b.Name || a.Dest != b.Dest || !a.CreatedAt.Equal(b.CreatedAt) || len(a.Sources) != len(b.Sources) {
			t.Errorf("job %d is %+v, want %+v", i, a, b)
			continue
		}
		for k := range a.Sources {
			if a.Sources[k] != b.Sources[k] {
				t.Errorf("job %s source %d is %q, want %q", a.ID, k, a.Sources[k].Path, b.Sources[k].Path)
			}
		}
	}
}

func TestJobsAreKeptAndReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "jobs.db")
	s := openIt(t, path)
	if len(s.Jobs()) != 0 || s.Settings().Appearance != AppearanceSystem {
		t.Fatalf("a new store holds %v, %q; want nothing, and the system's appearance", s.Jobs(), s.Settings().Appearance)
	}
	work, photos := job("a", "工作", "/me/Documents/项目", "/me/notes.txt"), job("b", "照片", "/me/Pictures")
	if err := s.Put(work); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(photos); err != nil {
		t.Fatal(err)
	}
	// What was put is what the view edits.
	if len(s.Jobs()) != 2 || s.Job("a") != work || s.Jobs()[1] != photos || s.Job("zz") != nil {
		t.Errorf("in memory: %v", s.Jobs())
	}

	sameJobs(t, openIt(t, path).Jobs(), work, photos)
}

func TestPutReplacesAJobWhereItIs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.db")
	s := openIt(t, path)
	work, photos := job("a", "工作", "/me/Documents/项目"), job("b", "照片")
	s.Put(work)
	s.Put(photos)
	// The view changes the job it has, and puts it again.
	work.Name = "工作文件"
	work.Dest = "/Volumes/Other"
	work.Sources = []model.Source{{Path: "/me/Documents"}, {Path: "/me/Desktop"}}
	s.Put(work)
	if len(s.Jobs()) != 2 || s.Jobs()[0] != work {
		t.Fatalf("after putting a job again: %v", s.Jobs())
	}
	changed := job("a", "工作文件", "/me/Documents", "/me/Desktop")
	changed.Dest = "/Volumes/Other"
	sameJobs(t, openIt(t, path).Jobs(), changed, photos)
}

func TestRemoveTakesAJobOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.db")
	s := openIt(t, path)
	s.Put(job("a", "工作", "/me/Documents/项目", "/me/notes.txt"))
	s.Put(job("b", "照片", "/me/Pictures"))
	if err := s.Remove("a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("not-there"); err != nil {
		t.Errorf("removing what is not there: %v", err)
	}
	if n := len(s.Jobs()); n != 1 || s.Jobs()[0].ID != "b" {
		t.Errorf("%d jobs left: %v", n, s.Jobs())
	}
	var left int
	s.db.QueryRow(`SELECT count(*) FROM sources`).Scan(&left)
	if left != 1 {
		t.Errorf("%d sources left in the database, want the one of job b", left)
	}
	sameJobs(t, openIt(t, path).Jobs(), job("b", "照片", "/me/Pictures"))
}

func TestSettingsAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.db")
	openIt(t, path).SetAppearance(AppearanceDark)
	again := openIt(t, path)
	if again.Settings().Appearance != AppearanceDark {
		t.Errorf("the appearance is %q, want dark", again.Settings().Appearance)
	}
	again.SetAppearance(AppearanceSystem)
	if openIt(t, path).Settings().Appearance != AppearanceSystem {
		t.Error("the appearance did not go back to the system's")
	}
}

func TestExportThenImport(t *testing.T) {
	folder := t.TempDir()
	here := openIt(t, filepath.Join(folder, "here", "jobs.db"))
	work, photos := job("a", "工作", "/me/Documents/项目", "/me/notes.txt"), job("b", "照片", "/me/Pictures")
	here.Put(work)
	here.Put(photos)
	here.SetAppearance(AppearanceDark)

	exported := filepath.Join(folder, "iBackup 备份列表.ibackup")
	if err := here.Export(exported); err != nil {
		t.Fatal(err)
	}
	// The file is a database with the jobs, and not this computer's appearance.
	db, err := open(exported, "mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	inFile, err := readJobs(db)
	if err != nil {
		t.Fatal(err)
	}
	sameJobs(t, inFile, work, photos)
	if appearance, _ := readSetting(db, "appearance"); appearance != "" {
		t.Errorf("the export holds the appearance %q", appearance)
	}
	db.Close()
	// Exporting again over the same file is fine, over the app's own file is not.
	if err := here.Export(exported); err != nil {
		t.Errorf("exporting again: %v", err)
	}
	if err := here.Export(here.Path()); !errors.Is(err, ErrOwnFile) {
		t.Errorf("exporting over the database in use: %v, want ErrOwnFile", err)
	}

	// Another computer, with a job of its own and another with an ID it shares.
	there := openIt(t, filepath.Join(folder, "there", "jobs.db"))
	theirPhotos := job("b", "我的照片", "/home/me/Photos")
	theirPhotos.Dest = "/media/disk"
	theirs := job("c", "合同", "/home/me/Contracts")
	there.Put(theirPhotos)
	there.Put(theirs)
	added, already, err := there.Import(exported)
	if err != nil || added != 1 || already != 1 {
		t.Fatalf("import: %d came, %d were there, %v; want 1 and 1", added, already, err)
	}
	sameJobs(t, there.Jobs(), theirPhotos, theirs, work)
	// The one that came is the store's now, and is there the next day.
	came := there.Job("a")
	if came == nil || came.Sources[1].Path != "/me/notes.txt" {
		t.Errorf("the job that came: %+v", came)
	}
	sameJobs(t, openIt(t, there.Path()).Jobs(), theirPhotos, theirs, work)

	// What is already there in full adds nothing.
	if added, already, err := there.Import(exported); err != nil || added != 0 || already != 2 {
		t.Errorf("importing again: %d came, %d were there, %v; want 0 and 2", added, already, err)
	}
}

func TestImportRefusesWhatIsNotAList(t *testing.T) {
	folder := t.TempDir()
	s := openIt(t, filepath.Join(folder, "jobs.db"))
	text := filepath.Join(folder, "notes.txt")
	os.WriteFile(text, []byte("not a database"), 0o644)
	if _, _, err := s.Import(text); !errors.Is(err, ErrNotAList) {
		t.Errorf("a text file: %v, want ErrNotAList", err)
	}
	// A database another program made is not one either.
	other := filepath.Join(folder, "other.db")
	db, _ := open(other)
	db.Exec(`CREATE TABLE t (x)`)
	db.Close()
	if _, _, err := s.Import(other); !errors.Is(err, ErrNotAList) {
		t.Errorf("another database: %v, want ErrNotAList", err)
	}
	if _, _, err := s.Import(filepath.Join(folder, "gone.ibackup")); err == nil {
		t.Error("a file that is not there imports")
	}
	if len(s.Jobs()) != 0 {
		t.Errorf("something came of files that are not lists: %v", s.Jobs())
	}
}

func TestTheJSONFileIsMovedIntoTheDatabase(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "jobs.db")
	work := job("a", "工作", "/me/Documents/项目", "/me/notes.txt")
	old, _ := json.Marshal(legacyData{Version: 1, Jobs: []*model.Job{work, {ID: "", Name: "没有编号"}}, Settings: Settings{Appearance: AppearanceLight}})
	os.WriteFile(filepath.Join(folder, "jobs.json"), old, 0o644)

	s := openIt(t, path)
	sameJobs(t, s.Jobs(), work)
	if s.Settings().Appearance != AppearanceLight {
		t.Errorf("the appearance is %q, want light", s.Settings().Appearance)
	}
	if _, err := os.Stat(filepath.Join(folder, "jobs.json.migrated")); err != nil {
		t.Errorf("the old file was not set aside: %v", err)
	}
	// It is not taken twice: a job put since stays, and the old one does not come back.
	s.Remove("a")
	s.Put(job("b", "照片"))
	sameJobs(t, openIt(t, path).Jobs(), job("b", "照片"))

	// A file that cannot be read is kept, and the app starts with nothing.
	broken := filepath.Join(folder, "broken")
	os.MkdirAll(broken, 0o755)
	os.WriteFile(filepath.Join(broken, "jobs.json"), []byte("{not json"), 0o644)
	if s := openIt(t, filepath.Join(broken, "jobs.db")); len(s.Jobs()) != 0 {
		t.Errorf("a broken file gave %v", s.Jobs())
	}
	if _, err := os.Stat(filepath.Join(broken, "jobs.json.broken")); err != nil {
		t.Errorf("the broken file was not kept beside the database: %v", err)
	}
}
