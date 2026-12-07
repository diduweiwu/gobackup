package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ibackup/internal/store"
	"ibackup/internal/volumes"
)

// fake is what the system would answer, in tests.
type fake struct {
	files  []string
	folder string
	// save is where a save dialog says a file goes, file what an open dialog
	// picks for one; "" is a canceled dialog.
	save    string
	file    string
	trashed []string
	looks   []string
}

func (f *fake) services() services {
	return services{
		pickFiles:     func() []string { return f.files },
		pickFolder:    func(string) (string, bool) { return f.folder, f.folder != "" },
		pickSave:      func(_, _ string) (string, bool) { return f.save, f.save != "" },
		pickFile:      func(string) (string, bool) { return f.file, f.file != "" },
		reveal:        func(string) {},
		trash:         func(p string) error { f.trashed = append(f.trashed, p); return os.Remove(p) },
		listVolumes:   volumes.List,
		setAppearance: func(s mygo.ThemeSource) { f.looks = append(f.looks, string(s)) },
	}
}

// newTestApp makes an app on a temporary folder, whose work runs inline on
// the calling thread, with the system answered by a fake.
func newTestApp(t *testing.T) (*app, *fake, string) {
	t.Helper()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "data", "jobs.db"))
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{}
	a := newApp(st)
	a.inline = true
	a.svc = f.services()
	return a, f, root
}

// put writes a file, making the folders on its way.
func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

// tester starts the app's view in a window the size of the real one, with
// the room the window controls of a Mac take.
func tester(a *app) *ui.Tester {
	tt := ui.NewTester(a.view, 1120, 760)
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 84, Right: 0, Bottom: 30})
	tt.Frame()
	return tt
}

// sized writes a file of n bytes: unlike one written with another salt, as
// a backup keeps each content once.
func sized(t *testing.T, path string, n int, salt byte) {
	t.Helper()
	data := make([]byte, n)
	for i := range min(n, 4096) {
		data[i] = salt + byte(i%251)
	}
	put(t, path, string(data))
}

// richApp is an app with a job that was backed up, as a user leaves it.
func richApp(t *testing.T) (*app, *fake, string, string) {
	t.Helper()
	a, f, root := newTestApp(t)
	site := filepath.Join(root, "Documents", "项目资料")
	sized(t, filepath.Join(site, "预算.xlsx"), 88_064, 1)
	sized(t, filepath.Join(site, "合同", "2026.pdf"), 1_245_184, 2)
	put(t, filepath.Join(site, "会议记录.md"), "# 会议记录\n")
	trip := filepath.Join(root, "Pictures", "旅行")
	for i, size := range []int{3_355_443, 2_726_297, 4_194_304} {
		sized(t, filepath.Join(trip, fmt.Sprintf("IMG_000%d.jpg", i+1)), size, byte(10+i))
	}
	notes := filepath.Join(root, "Documents", "笔记.txt")
	put(t, notes, "things to keep\n")
	dest := filepath.Join(root, "备份盘")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	a.newJob()
	job := a.store.Jobs()[0]
	job.Name = "工作资料"
	a.addSources(job, []string{site, trip, notes})
	a.setDest(job, dest)
	a.startBackup(job)
	sized(t, filepath.Join(site, "报价单.xlsx"), 65_536, 7)
	sized(t, filepath.Join(trip, "IMG_0004.jpg"), 2_936_012, 20)
	a.startBackup(job)
	put(t, notes, "things to keep\nand more\n")
	a.startBackup(job)
	// Spread the versions over the days, as a history really is.
	snaps := a.snaps[job.ID]
	for i, snap := range snaps {
		snap.Time = time.Now().Add(time.Duration(i-len(snaps)) * 35 * time.Hour)
	}
	job.Dest = dest
	a.watch(job)
	tt := tester(a)
	tt.Frame()
	return a, f, site, notes
}

// TestRender writes the pages as pictures, to look at them, and for the
// README:
//
//	IBACKUP_RENDER=/tmp/ibackup-shots go test -run TestRender
func TestRender(t *testing.T) {
	dir := os.Getenv("IBACKUP_RENDER")
	if dir == "" {
		t.Skip("set IBACKUP_RENDER to a folder to write the pages as PNG files")
	}
	os.MkdirAll(dir, 0o755)
	// A window a little taller than the app's, that a page shows whole.
	const width, height = 1180, 880
	shot := func(name string, dark bool, make func() (*app, *fake)) {
		a, f := make()
		tt := ui.NewTesterWith(a.view, width, height, ui.TesterOptions{Dark: dark})
		tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 84, Right: 0, Bottom: 30})
		for range 3 {
			tt.Frame()
		}
		file, err := os.Create(filepath.Join(dir, name+map[bool]string{true: "-dark.png", false: "-light.png"}[dark]))
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err := png.Encode(file, tt.Image()); err != nil {
			t.Fatal(err)
		}
		_ = f
	}

	// Each page in both appearances, over a job that was backed up.
	fresh := func() (*app, *fake) { a, f, _ := newTestApp(t); return a, f }
	rich := func() (*app, *fake) {
		a, f, _, _ := richApp(t)
		a.renaming = "" // the job was named long ago
		return a, f
	}
	at := func(i int) func() (*app, *fake) {
		return func() (*app, *fake) { a, f := rich(); a.jobStep = i; return a, f }
	}
	settings := func() (*app, *fake) { a, f := fresh(); a.page = pageSettings; return a, f }
	about := func() (*app, *fake) { a, f := fresh(); a.page = pageAbout; return a, f }
	naming := func() (*app, *fake) { a, f := fresh(); a.newJob(); return a, f }
	cleaning := func() (*app, *fake) { a, f := rich(); a.askPrune(a.store.Jobs()[0]); return a, f }
	conflicting := func() (*app, *fake) {
		a, f, _, _ := richApp(t)
		// The lists disagree, as an imported list can: the location is in
		// what the job backs up.
		job := a.store.Jobs()[0]
		job.Dest = filepath.Join(job.Sources[0].Path, "备份")
		os.MkdirAll(job.Dest, 0o755)
		a.jobStep = stepSources
		return a, f
	}
	disks := func() (*app, *fake) {
		a, f := rich()
		a.loadVolumes()
		a.dest = &destPicker{job: a.store.Jobs()[0], open: true}
		return a, f
	}
	restoring := func() (*app, *fake) {
		a, f, site, notes := richApp(t)
		// Files changed on the computer since the first version.
		put(t, filepath.Join(site, "会议记录.md"), "# changed on this computer\n")
		put(t, notes, "edited here\n")
		a.openRestore(a.store.Jobs()[0], a.snaps[a.store.Jobs()[0].ID][0])
		return a, f
	}
	for _, dark := range []bool{false, true} {
		shot("welcome", dark, fresh)
		shot("job", dark, rich)
		shot("sources", dark, at(stepSources))
		shot("dest", dark, at(stepDest))
		shot("history", dark, at(stepHistory))
		shot("conflict", dark, conflicting)
		shot("naming", dark, naming)
		shot("clean", dark, cleaning)
		shot("dest-picker", dark, disks)
		shot("restore", dark, restoring)
		shot("settings", dark, settings)
		shot("about", dark, about)
	}
}
