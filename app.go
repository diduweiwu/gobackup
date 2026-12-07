package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ibackup/internal/backup"
	"ibackup/internal/backup/disk"
	"ibackup/internal/backup/model"
	"ibackup/internal/backup/repo"
	"ibackup/internal/backup/scan"
	"ibackup/internal/store"
	"ibackup/internal/volumes"
)

// pageSettings is the sidebar's page of the settings, and pageAbout the
// one of what the app is; a job has its ID.
const (
	pageSettings = "settings"
	pageAbout    = "about"
)

// The steps of the page of a job, in the order its work goes.
const (
	stepName = iota
	stepSources
	stepDest
	stepHistory
)

// stepNames is what the timeline calls the steps.
var stepNames = [...]string{"名称配置", "内容列表", "备份位置", "备份记录"}

// services is what the app needs from the system. The view takes it as a
// value, so that a test can give it one of its own.
type services struct {
	// pickFiles shows the system's dialog for files to back up; nil when canceled.
	pickFiles func() []string
	// pickFolder shows the system's dialog for a folder; false when canceled.
	pickFolder func(title string) (string, bool)
	// pickSave shows the system's dialog for where to write a file called
	// name; false when canceled.
	pickSave func(title, name string) (string, bool)
	// pickFile shows the system's dialog for one file; false when canceled.
	pickFile func(title string) (string, bool)
	// reveal shows a path in the file manager.
	reveal func(path string)
	// trash takes a file to the trash.
	trash func(path string) error
	// listVolumes lists the disks of the computer.
	listVolumes func() ([]volumes.Volume, error)
	// setAppearance makes the app light, dark, or as the system is.
	setAppearance func(mygo.ThemeSource)
	// appVersion names the version the build wrote, and dataPath is where
	// the app keeps its lists: both need the running app.
	appVersion func() string
	dataPath   func() string
}

// operation is a backup or a restore under way for a job.
type operation struct {
	kind   string // "backup" or "restore"
	cancel context.CancelFunc
	// update is the last progress the work reported, from its goroutine.
	update atomic.Pointer[backup.Update]
}

// report is a message about a job that stays until it is closed.
type report struct {
	jobID string
	kind  string // "error" or "warning"
	title string
	lines []string
}

// measure is what a source holds, as last counted.
type measure struct {
	files, size int64
	// exists when the source is where the job says, and folder when it is one.
	exists, folder bool
	at             time.Time
}

// diskInfo is the room on a job's disk, as last looked at.
type diskInfo struct {
	there       bool
	free, total int64
	volume      string
	fileSystem  string
	at          time.Time
}

// confirmation is an alert waiting for the user's answer.
type confirmation struct {
	open          bool
	title, detail string
	buttons       []ui.AlertButton
	onDone        func(choice int)
}

// app is the state the window shows. Its view builds the interface from it
// on the main thread; work on other goroutines changes it through post.
type app struct {
	store *store.Store
	win   *mygo.Window
	svc   services
	// inline does at once, on the calling thread, what the app does on a
	// goroutine: tests use it, as they have no main loop.
	inline bool

	page   string // the job shown, pageSettings, or "" for the welcome page
	jobStep int   // the step of the job's page the timeline shows
	toasts []string
	// report stays until closed; nil when there is none.
	report *report

	ops    map[string]*operation // by job ID
	snaps  map[string][]*model.Snapshot
	stats  map[string]backup.Stats
	loaded map[string]bool // whose snapshots were read

	measures  map[string]measure // by source path
	measuring map[string]bool
	disks     map[string]diskInfo // by job ID
	probing   map[string]bool
	volumes   []volumes.Volume

	appearance int // the segment chosen in the settings

	refreshGen atomic.Int64
	lastPing   atomic.Int64

	// The overlays, each nil while closed.
	dest       *destPicker
	restore    *restoreFlow
	prune      *pruneFlow
	confirm    *confirmation
	forceClose bool // a quit the user confirmed, though work is under way

	// renaming is the job whose name the page is editing, with the name it
	// had, to put back if the edit is canceled; "" is none.
	renaming       string
	renameOriginal string
}

func newApp(st *store.Store) *app {
	a := &app{
		store: st, page: firstPage(st),
		ops:   map[string]*operation{},
		snaps: map[string][]*model.Snapshot{},
		stats: map[string]backup.Stats{}, loaded: map[string]bool{},
		measures: map[string]measure{}, measuring: map[string]bool{},
		disks: map[string]diskInfo{}, probing: map[string]bool{},
	}
	a.appearance = appearanceIndex(st.Settings().Appearance)
	return a
}

func firstPage(st *store.Store) string {
	if jobs := st.Jobs(); len(jobs) > 0 {
		return jobs[0].ID
	}
	return ""
}

// shownJob is the job the window shows: the one the sidebar chose, or the
// first there is, so the page of a job never shows nothing.
func (a *app) shownJob() *model.Job {
	if job := a.store.Job(a.page); job != nil {
		return job
	}
	if jobs := a.store.Jobs(); len(jobs) > 0 {
		return jobs[0]
	}
	return nil
}

// conflicts says which sources of the job overlap its backup location: a
// backup would read its own files, larger each time. It reads only the
// lists, so the view asks of it as it builds; the engine decides the same
// again over the paths as they are on the disk, when a backup starts.
func (a *app) conflicts(job *model.Job) []backup.Overlap {
	return backup.Overlaps(job)
}

// ---- threads ----

// go runs fn away from the view: on a goroutine, or at once when inline.
func (a *app) go_(fn func()) {
	if a.inline {
		fn()
		return
	}
	go fn()
}

// post runs fn on the view's thread, and draws a frame after it.
func (a *app) post(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}

// ping asks for a frame for progress, at most twelve times a second.
func (a *app) ping() {
	if a.win == nil {
		return
	}
	now := time.Now().UnixMilli()
	if last := a.lastPing.Load(); now-last < 80 || !a.lastPing.CompareAndSwap(last, now) {
		return
	}
	a.win.Invalidate()
}

// busy says whether a backup or a restore is under way for the job, or for
// any job when id is "".
func (a *app) busy(id string) bool {
	if id == "" {
		return len(a.ops) > 0
	}
	return a.ops[id] != nil
}

func (a *app) cancelAll() {
	for _, op := range a.ops {
		op.cancel()
	}
}

// toast shows a short message when the view next draws.
func (a *app) toast(message string) { a.toasts = append(a.toasts, message) }

func (a *app) toastErr(err error) {
	if err != nil {
		a.toast(err.Error())
	}
}

// show puts a message on the page of the job, in place of the last one.
func (a *app) show(r *report) { a.report = r }

// saved stores what changed in the jobs, or says that it could not.
func (a *app) saved(err error) {
	if err != nil {
		a.toast("无法保存:" + err.Error())
	}
}

// ---- jobs ----

func (a *app) newJob() {
	job := &model.Job{
		ID: model.NewID(), Name: fmt.Sprintf("备份任务 %d", len(a.store.Jobs())+1), CreatedAt: time.Now(),
	}
	a.saved(a.store.Put(job))
	a.page = job.ID
	// A new job opens with its name ready to edit, as its first step.
	a.renaming, a.renameOriginal = job.ID, job.Name
	a.toast("已创建 " + job.Name)
}

// editName opens the page's editing of the job's name.
func (a *app) editName(job *model.Job) {
	a.renaming, a.renameOriginal = job.ID, job.Name
}

// keepName keeps the name being typed, and leaves the editing.
func (a *app) keepName(job *model.Job) {
	if a.renaming != job.ID {
		return
	}
	a.rename(job) // trims, and saves
	a.renaming = ""
}

// cancelName puts the name it had back, and leaves the editing.
func (a *app) cancelName(job *model.Job) {
	if a.renaming != job.ID {
		return
	}
	job.Name = a.renameOriginal
	a.saved(a.store.Put(job))
	a.renaming = ""
}

// rename keeps the name typed in the page, as the sidebar shows it.
func (a *app) rename(job *model.Job) {
	job.Name = strings.TrimSpace(job.Name)
	if job.Name == "" {
		job.Name = "未命名任务"
	}
	a.saved(a.store.Put(job))
}

func (a *app) askRemove(job *model.Job) {
	a.confirm = &confirmation{
		open:    true,
		title:   "移除「" + job.Name + "」?",
		detail:  "任务会从列表里移除。备份磁盘上已有的版本可以一并删除,或留着以后再导入。",
		buttons: []ui.AlertButton{{Label: "取消"}, {Label: "仅移除任务"}, {Label: "移除并删除备份文件", Destructive: true}},
		onDone: func(choice int) {
			if choice == 0 {
				return
			}
			id := job.ID
			a.saved(a.store.Remove(id))
			delete(a.snaps, id)
			a.page = firstPage(a.store)
			if choice == 2 {
				a.go_(func() {
					err := backup.DeleteData(job)
					a.post(func() { a.toastErr(err) })
				})
			}
		},
	}
}

// pickSources asks for files or folders and adds them to the job.
func (a *app) pickSources(job *model.Job, files bool) {
	id := job.ID
	a.go_(func() {
		var paths []string
		if files {
			paths = a.svc.pickFiles()
		} else if path, ok := a.svc.pickFolder("选择要备份的文件夹"); ok {
			paths = []string{path}
		}
		if len(paths) > 0 {
			a.post(func() { a.addSources(a.store.Job(id), paths) })
		}
	})
}

// addSources adds paths to the job's sources: neither one it has, nor one
// below a folder it has. A folder that holds sources it had takes their place.
func (a *app) addSources(job *model.Job, paths []string) {
	if job == nil || a.busy(job.ID) {
		return
	}
	var add []model.Source
	for _, p := range paths {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		// A path in the user's home is stored below "~", so the list can
		// carry it to another computer, whose user has another name.
		p = model.HomePath(filepath.Clean(p))
		if p == "" || contains(job.Sources, p) || contains(add, p) || a.coveredBy(job.Sources, p) {
			continue
		}
		add = append(add, model.Source{Path: p})
	}
	if len(add) == 0 {
		a.toast("这些已经在备份内容里了")
		return
	}
	kept := job.Sources[:0]
	for _, src := range job.Sources {
		if !under(add, src.Path) {
			kept = append(kept, src)
		}
	}
	job.Sources = append(kept, within(add)...)

	// What a source gains must not overlap the location: the backup would
	// read its own files. A path that does is left out, and said so.
	if job.Dest != "" {
		var conflict *model.Source
		filtered := job.Sources[:0]
		for i, src := range job.Sources {
			if holds, inside := backup.OverlapsRepo(job.Dest, job.ID, src.Path); holds || inside {
				conflict = &job.Sources[i]
				continue
			}
			filtered = append(filtered, src)
		}
		if conflict != nil {
			job.Sources = filtered
			a.toast("「" + filepath.Base(conflict.Path) + "」和备份位置冲突,没有添加")
		}
	}
	a.saved(a.store.Put(job))
	a.refresh(job.ID)
}

// within takes out the paths below one of the folders among them: a file
// dropped with the folder that holds it is backed up with it.
func within(paths []model.Source) []model.Source {
	var kept []model.Source
	for _, p := range paths {
		folder := scan.Stat(p.Path) == scan.SourceFolder
		if !folder && under(paths, p.Path) {
			continue
		}
		kept = append(kept, p)
	}
	return kept
}

// contains says whether path is among the sources.
func contains(sources []model.Source, path string) bool {
	for _, s := range sources {
		if s.Path == path {
			return true
		}
	}
	return false
}

// coveredBy says whether a source the page has counted is a folder that
// holds path.
func (a *app) coveredBy(sources []model.Source, path string) bool {
	for _, s := range sources {
		if a.measures[s.Path].folder && under([]model.Source{s}, path) {
			return true
		}
	}
	return false
}

// under says whether path is below one of the folders: a path is not below itself.
func under(folders []model.Source, path string) bool {
	sep := string(filepath.Separator)
	for _, f := range folders {
		if path != f.Path && strings.HasPrefix(path+sep, f.Path+sep) {
			return true
		}
	}
	return false
}

func (a *app) removeSource(job *model.Job, path string) {
	if a.busy(job.ID) {
		return
	}
	kept := job.Sources[:0]
	for _, s := range job.Sources {
		if s.Path != path {
			kept = append(kept, s)
		}
	}
	job.Sources = kept
	delete(a.measures, path)
	a.saved(a.store.Put(job))
}

func (a *app) setDest(job *model.Job, dest string) {
	// A location in the user's home is stored below "~", so a list can
	// carry it to another computer, whose user has another name.
	dest = model.HomePath(filepath.Clean(dest))
	// A location inside what the job backs up would be backed up with it.
	if len(job.Sources) > 0 {
		probe := *job
		probe.Dest = dest
		if overlaps := backup.Overlaps(&probe); len(overlaps) > 0 {
			a.toast("备份位置和备份内容有冲突:" + overlaps[0].String())
			return
		}
	}
	job.Dest = dest
	a.saved(a.store.Put(job))
	a.disks[job.ID] = diskInfo{}
	a.refresh(job.ID)
}

// ---- reading the disks ----

// watch keeps fresh what the page shows of a job: the size of its sources
// and the room on its disk. It starts what is stale, and does nothing else.
func (a *app) watch(job *model.Job) {
	for _, src := range job.Sources {
		if m, ok := a.measures[src.Path]; !ok || time.Since(m.at) > 15*time.Second {
			a.measure(src.Path)
		}
	}
	if d, ok := a.disks[job.ID]; !ok || time.Since(d.at) > 15*time.Second {
		a.probeDest(job)
	}
	if !a.loaded[job.ID] {
		a.refresh(job.ID)
	}
}

// measure counts what a source holds, away from the view.
func (a *app) measure(path string) {
	if a.measuring[path] {
		return
	}
	a.measuring[path] = true
	a.go_(func() {
		status := scan.Stat(path)
		files, size := scan.Measure(path)
		a.post(func() {
			delete(a.measuring, path)
			a.measures[path] = measure{
				files: int64(files), size: size, at: time.Now(),
				exists: status != scan.SourceMissing, folder: status == scan.SourceFolder,
			}
		})
	})
}

// remeasure makes the sizes of the job's sources be counted again.
func (a *app) remeasure(job *model.Job) {
	for _, src := range job.Sources {
		delete(a.measures, src.Path)
	}
}

// probeDest looks at the job's disk: whether it is there, and its room.
func (a *app) probeDest(job *model.Job) {
	if job.Dest == "" || a.probing[job.ID] {
		return
	}
	a.probing[job.ID] = true
	dest := model.ExpandHome(job.Dest)
	a.go_(func() {
		var d diskInfo
		if info, err := os.Stat(dest); err == nil && info.IsDir() {
			d.there = true
			d.free, d.total, _ = disk.FreeSpace(dest)
		}
		a.post(func() {
			delete(a.probing, job.ID)
			d.at = time.Now()
			d.volume, d.fileSystem = a.volumeOf(dest)
			a.disks[job.ID] = d
		})
	})
}

// loadVolumes lists the disks of the computer, as the destination picker shows them.
func (a *app) loadVolumes() {
	if a.svc.listVolumes == nil {
		return
	}
	a.go_(func() {
		vols, _ := a.svc.listVolumes()
		a.post(func() { a.volumes = vols })
	})
}

// volumeOf names the disk a path is on, and its file system.
func (a *app) volumeOf(path string) (name, fs string) {
	best := ""
	for _, v := range a.volumes {
		if strings.HasPrefix(path, v.Path) && len(v.Path) > len(best) {
			best, name, fs = v.Path, v.Name, v.FS
		}
	}
	return name, fs
}

// refresh reads a job's snapshots and what its repo holds, away from the view.
func (a *app) refresh(id string) {
	job := a.store.Job(id)
	if job == nil {
		return
	}
	dir := job.Repo()
	gen := a.refreshGen.Add(1)
	a.go_(func() {
		snaps, _ := repo.List(dir)
		stats, _ := backup.MeasureRepo(dir)
		a.post(func() {
			if gen != a.refreshGen.Load() {
				return // a later refresh is on its way
			}
			a.snaps[id], a.stats[id], a.loaded[id] = snaps, stats, true
		})
	})
}

func (a *app) refreshAll() {
	for _, j := range a.store.Jobs() {
		a.refresh(j.ID)
	}
}

// needsAttention says whether the sidebar marks the job: a source or its
// disk is not where the job says.
func (a *app) needsAttention(id string) bool {
	job := a.store.Job(id)
	if job == nil {
		return false
	}
	if d, ok := a.disks[id]; ok && !d.there && !d.at.IsZero() {
		return true
	}
	for _, src := range job.Sources {
		if m, ok := a.measures[src.Path]; ok && !m.exists {
			return true
		}
	}
	return false
}

// ---- backup ----

// startBackup backs the job up on a goroutine, or at once when inline.
func (a *app) startBackup(job *model.Job) {
	if a.busy(job.ID) {
		return
	}
	if len(job.Sources) == 0 {
		a.toast(backup.ErrNoSources.Error())
		return
	}
	if overlaps := a.conflicts(job); len(overlaps) > 0 {
		a.toast("备份位置和备份内容有冲突:" + overlaps[0].String())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	op := &operation{kind: "backup", cancel: cancel}
	a.ops[job.ID] = op
	a.report = nil
	id := job.ID
	a.go_(func() {
		_, warnings, err := backup.Backup(ctx, clone(job), &backup.Options{Progress: func(u backup.Update) {
			op.update.Store(&u)
			a.ping()
		}})
		a.post(func() {
			delete(a.ops, id)
			a.finish(id, warnings, err, "备份")
		})
	})
}

// finish shows how a backup ended, and reads its repo again.
func (a *app) finish(id string, warnings []model.Warning, err error, what string) {
	switch {
	case errors.Is(err, context.Canceled):
		a.toast(what + "已取消")
	case err != nil:
		a.show(&report{jobID: id, kind: "error", title: what + "没有完成", lines: []string{err.Error()}})
	case len(warnings) > 0:
		a.show(&report{jobID: id, kind: "warning",
			title: fmt.Sprintf("%s完成,但有 %d 项没有成功", what, len(warnings)),
			lines: warningLines(warnings)})
		a.toast(what + "完成")
	default:
		a.toast(what + "完成")
	}
	a.refresh(id)
	if job := a.store.Job(id); job != nil {
		a.remeasure(job)
	}
}

// clone copies a job for a goroutine, as the view may edit the original.
func clone(job *model.Job) *model.Job {
	c := *job
	c.Sources = append([]model.Source(nil), job.Sources...)
	return &c
}

// warningLines lists what went wrong, and the rest as a count.
func warningLines(warnings []model.Warning) []string {
	const most = 8
	lines := make([]string, 0, len(warnings))
	for i, w := range warnings {
		if i == most {
			lines = append(lines, fmt.Sprintf("…另有 %d 项", len(warnings)-most))
			break
		}
		lines = append(lines, w.Path+": "+w.Message)
	}
	return lines
}

// ---- snapshots ----

func (a *app) askDeleteSnapshot(job *model.Job, snap *model.Snapshot) {
	a.confirm = &confirmation{
		open:    true,
		title:   "删除 " + when(snap.Time) + " 的版本?",
		detail:  "这个版本将无法再恢复。其他版本,以及它们用到的文件,不受影响。",
		buttons: []ui.AlertButton{{Label: "取消"}, {Label: "删除版本", Destructive: true}},
		onDone: func(choice int) {
			if choice != 1 {
				return
			}
			a.go_(func() {
				err := backup.Delete(job.Repo(), snap.ID)
				a.post(func() {
					a.toastErr(err)
					a.refresh(job.ID)
				})
			})
		},
	}
}

// askPrune opens the dialog that deletes versions of the job, and clears
// what only they held from its disk.
func (a *app) askPrune(job *model.Job) {
	if len(a.snaps[job.ID]) == 0 || a.busy(job.ID) {
		return
	}
	a.prune = &pruneFlow{job: job, open: true}
}

// pruneRun deletes the chosen versions of the job, and then what only they
// held, away from the view. kept[i] says whether the version i of the
// job's list stays; the dialog shows that list newest first.
func (a *app) pruneRun(p *pruneFlow) {
	snaps := a.snaps[p.job.ID]
	var ids []string
	for i, keep := range p.kept {
		if !keep && i < len(snaps) {
			ids = append(ids, snaps[i].ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	job := p.job
	dir := job.Repo()
	a.go_(func() {
		var first error
		for _, id := range ids {
			if err := backup.Delete(dir, id); err != nil && first == nil {
				first = err
			}
		}
		var res *backup.PruneResult
		res, err := backup.Prune(dir)
		if first != nil {
			err = first
		}
		a.post(func() {
			switch {
			case err != nil:
				a.toastErr(err)
			case res.Removed == 0:
				a.toast(fmt.Sprintf("已删除 %d 个版本,没有要清理的文件", len(ids)))
			default:
				a.toast(fmt.Sprintf("已删除 %d 个版本,清理了 %s", len(ids), backup.FormatSize(res.Freed)))
			}
			a.refresh(job.ID)
		})
	})
}

// ---- restore ----

// openRestore starts preparing the restore of a snapshot: where each source
// can go, and what is already there.
func (a *app) openRestore(job *model.Job, snap *model.Snapshot) {
	if a.busy(job.ID) {
		return
	}
	a.restore = &restoreFlow{job: job, head: snap, open: true, keepOld: true}
	a.recheck()
}

// ---- what the window asks ----

// focus brings the window back, as a second start of the app asks.
func (a *app) focus() {
	if a.win != nil {
		a.win.Restore()
		a.win.Focus()
	}
}

// backupShown backs up the job the page shows.
func (a *app) backupShown() {
	if job := a.store.Job(a.page); job != nil {
		a.startBackup(job)
	}
}

// closing asks before it lets a backup or a restore be cut off.
func (a *app) closing(e *mygo.CloseEvent) {
	if !a.busy("") || a.forceClose {
		return
	}
	e.PreventDefault()
	a.confirm = &confirmation{
		open:    true,
		title:   "还有任务在进行",
		detail:  "现在退出,正在进行的备份或恢复会被中断。已经完成的版本不受影响。",
		buttons: []ui.AlertButton{{Label: "继续等待"}, {Label: "退出", Destructive: true}},
		onDone: func(choice int) {
			if choice != 1 {
				return
			}
			a.forceClose = true
			a.cancelAll()
			a.win.Close()
		},
	}
}

// ---- settings ----

// appearanceIndex is the segment of an appearance.
func appearanceIndex(appearance string) int {
	switch appearance {
	case store.AppearanceLight:
		return 0
	case store.AppearanceDark:
		return 1
	}
	return 2
}

func (a *app) setAppearance(index int) {
	name := []string{store.AppearanceLight, store.AppearanceDark, store.AppearanceSystem}[index]
	a.saved(a.store.SetAppearance(name))
	if a.svc.setAppearance != nil {
		a.svc.setAppearance(mygo.ThemeSource(name))
	}
}
