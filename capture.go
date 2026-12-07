//go:build capture

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"ibackup/internal/store"
)

// The capture build is the app with one thing more: once its window is up,
// it backs a job up twice, writes what the window shows to PNG files, in
// both appearances, and quits. It is a look at the real window on a machine
// that cannot take its picture:
//
//	go build -tags capture -o /tmp/ibackup-capture . && IBACKUP_CAPTURE=/tmp/shots /tmp/ibackup-capture
//
// It keeps its files, its lists and its backups in temporary folders.
func afterWindow(a *app) {
	dir := os.Getenv("IBACKUP_CAPTURE")
	if dir == "" {
		return
	}
	os.MkdirAll(dir, 0o755)
	a.post(func() {
		root, err := os.MkdirTemp("", "ibackup-capture")
		if err != nil {
			panic(err)
		}
		here, _ := os.Getwd()
		// A folder of files, as a user's documents, and one file on its own.
		docs := filepath.Join(root, "Documents", "项目资料")
		os.MkdirAll(docs, 0o755)
		for _, name := range []string{"go.mod", "main.go", "app.go", "view.go", "internal"} {
			copyTree(filepath.Join(here, name), filepath.Join(docs, name))
		}
		notes := filepath.Join(root, "Documents", "笔记.txt")
		os.WriteFile(notes, []byte("周一:整理发票\n"), 0o644)
		disk := filepath.Join(root, "备份盘")
		os.MkdirAll(disk, 0o755)

		a.newJob()
		job := a.store.Jobs()[0]
		job.Name = "工作文件"
		a.saved(a.store.Put(job))
		a.renaming = "" // the job was named long ago
		a.setDest(job, disk)
		a.addSources(job, []string{docs, notes})
		a.startBackup(job)
		// The files change, and are backed up again: two versions.
		time.AfterFunc(2*time.Second, func() {
			os.WriteFile(filepath.Join(docs, "预算.xlsx"), []byte("x"), 0o644)
			os.WriteFile(notes, []byte("周一:整理发票\n周二:报销\n"), 0o644)
			a.post(func() { a.startBackup(job) })
		})
	})

	// A window that is not on screen draws a frame only when asked, and
	// not for every request: so that a picture shows a state whole, frames
	// are asked for until it is taken. It shows no message of the moment.
	type shot struct {
		name string
		show func(*app)
	}
	openDest := func(a *app) { a.dest = &destPicker{job: a.store.Jobs()[0], open: true} }
	openClean := func(a *app) { a.askPrune(a.store.Jobs()[0]) }
	openRestore := func(a *app) {
		job := a.store.Jobs()[0]
		a.openRestore(job, a.snaps[job.ID][0]) // the first version: files changed since
	}
	atStep := func(i int) func(*app) { return func(a *app) { a.jobStep = i } }
	var shots []shot
	for _, look := range []struct{ name, appearance string }{
		{"light", store.AppearanceLight}, {"dark", store.AppearanceDark},
	} {
		page := func(open func(*app)) func(*app) {
			return func(a *app) {
				a.dest, a.restore, a.prune = nil, nil, nil
				a.setAppearance(appearanceIndex(look.appearance))
				if open != nil {
					open(a)
				}
			}
		}
		shots = append(shots,
			shot{look.name + "-job", page(atStep(stepName))},
			shot{look.name + "-sources", page(atStep(stepSources))},
			shot{look.name + "-history", page(atStep(stepHistory))},
			shot{look.name + "-clean", page(openClean)},
			shot{look.name + "-dest", page(openDest)},
			shot{look.name + "-restore", page(openRestore)},
		)
	}
	// A window that is not on screen draws a frame only when asked, and
	// not for every request: so that a picture shows the state whole, frames
	// are asked for until it is taken.
	at := 7 * time.Second
	for i, s := range shots {
		time.AfterFunc(at, func() { a.post(func() { a.toasts = nil; s.show(a) }) })
		for w := 1000 * time.Millisecond; w < 5200*time.Millisecond; w += 300 * time.Millisecond {
			time.AfterFunc(at+w, func() { a.post(func() {}) })
		}
		name, last := s.name, i == len(shots)-1
		time.AfterFunc(at+5600*time.Millisecond, func() {
			png, err := a.win.CapturePage()
			if err == nil {
				err = os.WriteFile(filepath.Join(dir, name+".png"), png, 0o644)
			}
			fmt.Fprintf(os.Stderr, "capture %s: %v\n", name, err)
			if last {
				mygo.App.Quit()
			}
		})
		at += 7 * time.Second
	}
}

// windowTweak opens the window without the material behind its sidebar: a
// picture cannot show what is behind a window, and without it the sidebar
// is as Windows and Linux show it. It is taller, to show a page whole.
func windowTweak(o *mygo.WindowOptions) {
	o.Vibrancy = mygo.VibrancyNone
	o.StateKey = "capture"
	o.Width, o.Height = 1180, 880
}

// copyTree copies a file or a folder tree.
func copyTree(from, to string) {
	info, err := os.Stat(from)
	if err != nil {
		return
	}
	if info.IsDir() {
		os.MkdirAll(to, 0o755)
		names, _ := os.ReadDir(from)
		for _, n := range names {
			copyTree(filepath.Join(from, n.Name()), filepath.Join(to, n.Name()))
		}
		return
	}
	data, err := os.ReadFile(from)
	if err == nil {
		os.WriteFile(to, data, 0o644)
	}
}
