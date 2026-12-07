package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"ibackup/internal/backup"
	"ibackup/internal/backup/model"
	"ibackup/internal/backup/repo"
	"ibackup/internal/volumes"
)

// destPicker is the dialog choosing where a job keeps its backups.
type destPicker struct {
	job  *model.Job
	open bool
}

// pruneFlow is the dialog deleting versions of a job and clearing what
// only they held: kept[i] says whether the job's version i stays, while
// the dialog lists them newest first.
type pruneFlow struct {
	job  *model.Job
	open bool
	kept []bool
}

// restoreFlow is a restore being prepared or run: where each source of the
// snapshot goes, what is already there, and what the user decided.
type restoreFlow struct {
	open bool
	job  *model.Job
	head *model.Snapshot // as a list shows it
	// snap is the snapshot with its entries, once read.
	snap *model.Snapshot
	// targets say where each source can go; chosen is where it goes, ""
	// until a source whose disk is gone is placed by hand.
	targets []backup.Target
	chosen  []string
	// checking while the targets are read again, after one is placed.
	checking bool
	// failed says why the snapshot could not be read.
	failed    string
	conflicts []backup.Conflict
	// kinds says of each source what it was when backed up: a file or a folder.
	kinds []model.EntryType
	// same counts the files that are already there, as their size and time say.
	same int
	// overwriteFile says of each conflict whether the snapshot's file replaces it.
	overwriteFile []bool
	// policy is what conflicts do until the user says otherwise of one;
	// applied is the policy the checkboxes were last set from.
	policy, applied bool
	// keepOld takes the files a restore replaces to the trash first.
	keepOld bool
	// rewrite writes the files that seem to be there already.
	rewrite bool

	op     *operation
	result *backup.RestoreResult
}

// overlays shows the dialog that is open, and the alert over all.
func (a *app) overlays(c *ui.Context) {
	if a.dest != nil {
		a.destDialog(c)
	}
	if a.restore != nil {
		a.restoreDialog(c)
	}
	if a.prune != nil {
		a.pruneDialog(c)
	}
	if cnf := a.confirm; cnf != nil {
		choice := ui.AlertDialogWith(c, &cnf.open, cnf.title, cnf.detail, cnf.buttons...)
		if !cnf.open {
			a.confirm = nil
			if choice >= 0 {
				cnf.onDone(choice)
			}
		}
	}
}

// ---- where the backups go ----

func (a *app) destDialog(c *ui.Context) {
	t := c.Theme()
	lk := colorsOf(t)
	p := a.dest
	ui.DialogBase(c, &p.open, func(backdrop, panel ui.Element) {
		dialog(c, backdrop, panel, lk, 640)
		panel.Children(func() {
			ui.Text(c, "选择备份位置").FontSize(17).Bold().SingleLine()
			ui.Text(c, "可以选一块磁盘,或电脑上的任意文件夹。备份会保存在它的「iBackup」文件夹里,每次备份增加一个版本。").
				FontSize(13).TextColor(t.TextMuted)
			if len(a.volumes) == 0 {
				ui.Row(c).Padding(12, 0).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c).Label("正在读取磁盘")
					ui.Text(c, "正在读取磁盘…").FontSize(13).TextColor(t.TextMuted)
				})
			}
			// A computer has a few disks; one with many scrolls.
			ui.Scroll(c).MaxHeight(330).Children(func() {
				ui.Column(c).Children(func() {
					for _, v := range a.volumes {
						a.volumeRow(c, p.job, v)
					}
				})
			})
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				browse := ui.Button(c, "选择其他文件夹…")
				browse.OnClick(func() { a.browseDest(p.job) })
				if ui.Button(c, "取消").Clicked() {
					p.open = false
				}
			})
		})
	})
	if !p.open {
		a.dest = nil
	}
}

// dialog styles a dialog's backdrop and its panel, as the app's dialogs look.
func dialog(c *ui.Context, backdrop, panel ui.Element, lk look, width float32) {
	backdrop.Background(ui.RGBA(0, 0, 0, 0.32))
	panel.Width(width).Radius(16).Background(lk.card).Border(1, lk.line).Padding(20).Gap(12)
}

// volumeRow is a disk the job can keep its backups on.
func (a *app) volumeRow(c *ui.Context, job *model.Job, v volumes.Volume) {
	t := c.Theme()
	lk := colorsOf(t)
	color := tintDisk
	if v.Kind == volumes.Internal {
		color = tintFile
	} else if v.Kind == volumes.Network {
		color = tintHistory
	}
	current := job.Dest != "" && strings.HasPrefix(model.ExpandHome(job.Dest)+string(filepath.Separator), v.Path+string(filepath.Separator))
	row := ui.Row(c.Key(v.Path)).Padding(10, 12).AlignItems(ui.Center).Gap(12).Radius(10)
	if row.Hovered() {
		row.Background(lk.hover)
	}
	row.Children(func() {
		tile(c, 34, icoDisk, color)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v.Name).Bold().SingleLine()
				ui.Text(c, v.Kind.String()).FontSize(12).TextColor(t.TextMuted).SingleLine()
				ui.Text(c, v.FS).FontSize(12).TextColor(t.TextMuted).SingleLine()
			})
			ui.Textf(c, "%s可用 %s,共 %s", v.Path, backup.FormatSize(v.Free), backup.FormatSize(v.Total)).
				FontSize(12).TextColor(t.TextMuted).SingleLine().TruncateMiddle()
		})
		if current {
			ui.Icon(c, icoCheck).FontSize(14).TextColor(t.Accent)
		}
		use := ui.Button(c, "使用")
		use.OnClick(func() {
			a.setDest(job, v.Path)
			if a.dest != nil {
				a.dest.open = false
			}
		})
	})
}

// browseDest asks for a folder of the user's own, away from the view.
func (a *app) browseDest(job *model.Job) {
	id := job.ID
	a.go_(func() {
		path, ok := a.svc.pickFolder("选择备份位置")
		if !ok {
			return
		}
		a.post(func() {
			if j := a.store.Job(id); j != nil {
				a.setDest(j, path)
			}
			if a.dest != nil && a.dest.job.ID == id {
				a.dest.open = false
			}
		})
	})
}

// ---- clearing old versions ----

// pruneDialog lists the job's versions to delete: the ones unchecked go,
// with the files only they held.
func (a *app) pruneDialog(c *ui.Context) {
	t := c.Theme()
	lk := colorsOf(t)
	p := a.prune
	ui.DialogBase(c, &p.open, func(backdrop, panel ui.Element) {
		dialog(c, backdrop, panel, lk, 600)
		panel.Children(func() {
			ui.Text(c, "清理备份空间").FontSize(17).Bold().SingleLine()
			ui.Text(c, "取消勾选要删除的版本。删除后,只被它们用到的文件会一并从备份盘清掉,其他版本不受影响。").
				FontSize(13).TextColor(t.TextMuted)
			snaps := a.snaps[p.job.ID]
			if len(p.kept) != len(snaps) { // they only grow while the dialog is open
				p.kept = make([]bool, len(snaps))
				for i := range p.kept {
					p.kept[i] = true
				}
			}
			var deleting int
			for _, keep := range p.kept {
				if !keep {
					deleting++
				}
			}
			// A computer has a few versions here and dozens elsewhere; one
			// with many scrolls. The newest is first, as the history shows
			// them.
			ui.Scroll(c).MaxHeight(330).Children(func() {
				ui.Column(c).Children(func() {
					for i := range snaps {
						n := len(snaps) - 1 - i
						a.pruneRow(c, p, n, snaps[n], i == 0)
					}
				})
			})
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					p.open = false
				}
				all := ui.Button(c, "清空全部记录")
				all.Disabled(len(snaps) == 0).OnClick(func() {
					a.confirm = &confirmation{
						open:   true,
						title:  "删除全部版本?",
						detail: fmt.Sprintf("这个任务的 %d 个版本会全部删掉,只被它们用到的文件会一并清掉,备份盘上只留下空目录。", len(snaps)),
						buttons: []ui.AlertButton{{Label: "取消"}, {Label: "删除全部", Destructive: true}},
						onDone: func(choice int) {
							if choice != 1 {
								return
							}
							for i := range p.kept {
								p.kept[i] = false
							}
							a.pruneRun(p)
							p.open = false
						},
					}
				})
				chosen := ui.PrimaryButton(c, "")
				chosen.Disabled(deleting == 0)
				chosen.OnClick(func() { a.pruneRun(p); p.open = false })
				chosen.Children(func() {
					if deleting > 0 {
						ui.Text(c, fmt.Sprintf("删除所选 %d 个版本", deleting)).SingleLine()
					} else {
						ui.Text(c, "删除所选版本").SingleLine()
					}
				})
			})
		})
	})
	if !p.open {
		a.prune = nil
	}
}

// pruneRow is one version of the dialog, with a check box keeping it.
func (a *app) pruneRow(c *ui.Context, p *pruneFlow, i int, snap *model.Snapshot, newest bool) {
	t := c.Theme()
	ui.Row(c.Key(snap.ID)).Padding(6, 8).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Checkbox(c, &p.kept[i], "").Label("保留 " + when(snap.Time))
		tile(c, 30, icoHistory, tintHistory)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, when(snap.Time)).SingleLine()
				if newest {
					ui.Badge(c, "最新").Background(t.Success.Alpha(0.15)).TextColor(t.Success)
				}
			})
			ui.Textf(c, "%s 个文件 · %s · 新增 %s", backup.FormatCount(int64(snap.Files)), backup.FormatSize(snap.Size),
				backup.FormatSize(snap.NewSize)).FontSize(12).TextColor(t.TextMuted).SingleLine()
		})
		if !p.kept[i] {
			ui.Text(c, "将删除").FontSize(12).TextColor(t.Danger).SingleLine()
		}
	})
}

// ---- restore ----

// recheck reads the snapshot, and looks again at where its sources would
// go, away from the view: the first time, and after a source is placed.
func (a *app) recheck() {
	f := a.restore
	if f == nil || f.checking {
		return
	}
	f.checking = true
	dir, id := f.job.Repo(), f.head.ID
	snap, chosen := f.snap, append([]string(nil), f.chosen...)
	a.go_(func() {
		var err error
		if snap == nil {
			if snap, err = repo.Load(dir, id); err == nil {
				chosen = targetPaths(backup.PlanTargets(snap))
			}
		}
		var conflicts []backup.Conflict
		var same int
		if err == nil {
			conflicts, same = backup.CheckRestore(snap, chosen)
		}
		a.post(func() {
			if a.restore != f {
				return // closed meanwhile
			}
			f.checking = false
			if err != nil {
				f.failed = "读不到这个版本的备份记录:" + err.Error()
				return
			}
			f.snap, f.targets, f.chosen = snap, backup.PlanTargets(snap), chosen
			f.conflicts, f.same, f.kinds = conflicts, same, sourceKinds(snap)
			f.overwriteFile = make([]bool, len(conflicts))
			f.applied = f.policy
			for i := range f.overwriteFile {
				f.overwriteFile[i] = f.policy
			}
		})
	})
}

// sourceKinds says of each source of the snapshot whether it was a file.
func sourceKinds(snap *model.Snapshot) []model.EntryType {
	kinds := make([]model.EntryType, len(snap.Sources))
	for i := range kinds {
		kinds[i] = model.Dir
	}
	for _, e := range snap.Entries {
		if e.Rel == "" && e.Src < len(kinds) {
			kinds[e.Src] = e.Type
		}
	}
	return kinds
}

func targetPaths(targets []backup.Target) []string {
	paths := make([]string, len(targets))
	for i, t := range targets {
		paths[i] = t.Target
	}
	return paths
}

// chooseTarget asks for a folder to put a source in whose own place is gone.
func (a *app) chooseTarget(i int) {
	f := a.restore
	if f == nil || f.snap == nil || i >= len(f.targets) || a.busy(f.job.ID) {
		return
	}
	original := f.targets[i].Original
	a.go_(func() {
		folder, ok := a.svc.pickFolder("选一个文件夹,「" + filepath.Base(original) + "」会放进去")
		if !ok {
			return
		}
		a.post(func() {
			if a.restore != f || i >= len(f.chosen) {
				return
			}
			f.chosen[i] = backup.Remap(original, folder)
			a.recheck()
		})
	})
}

// ready says whether the restore can start.
func (f *restoreFlow) ready() bool {
	if f.checking || f.snap == nil {
		return false
	}
	for _, where := range f.chosen {
		if where == "" {
			return false
		}
	}
	return true
}

// startRestore restores the snapshot as the user settled it.
func (a *app) startRestore() {
	f := a.restore
	if f == nil || !f.ready() || a.busy(f.job.ID) {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	op := &operation{kind: "restore", cancel: cancel}
	f.op = op
	a.ops[f.job.ID] = op
	snap, targets, dir := f.snap, append([]string(nil), f.chosen...), f.job.Repo()
	policy, keepOld, rewrite := f.policy, f.keepOld, f.rewrite
	decisions := map[string]bool{}
	for i, cf := range f.conflicts {
		decisions[cf.Target] = f.overwriteFile[i]
	}
	var trash func(string) error
	if keepOld {
		trash = a.svc.trash
	}
	id := f.job.ID
	a.go_(func() {
		res, err := backup.Restore(ctx, snap, dir, targets, &backup.RestoreOptions{
			Progress: func(u backup.Update) {
				op.update.Store(&u)
				a.ping()
			},
			Overwrite: func(target string) bool {
				if d, ok := decisions[target]; ok {
					return d
				}
				return policy
			},
			Trash:   trash,
			Rewrite: rewrite,
		})
		a.post(func() {
			delete(a.ops, id)
			if a.restore == f {
				f.op = nil
				f.result = res
				return
			}
			// The dialog was closed meanwhile: the page shows how it ended.
			if err != nil && !errors.Is(err, context.Canceled) {
				a.show(&report{jobID: id, kind: "error", title: "恢复没有完成", lines: []string{err.Error()}})
			} else {
				a.toast("恢复已结束")
			}
			if job := a.store.Job(id); job != nil {
				a.remeasure(job)
			}
		})
	})
}

// closeRestore ends the flow once nothing runs in it.
func (a *app) closeRestore(f *restoreFlow) {
	if a.restore == f && f.op == nil {
		a.restore = nil
		a.refresh(f.job.ID)
	}
}

func (a *app) restoreDialog(c *ui.Context) {
	lk := colorsOf(c.Theme())
	f := a.restore
	ui.DialogBase(c, &f.open, func(backdrop, panel ui.Element) {
		dialog(c, backdrop, panel, lk, 720)
		panel.Children(func() {
			switch {
			case f.op != nil:
				a.restoreProgress(c, f)
			case f.result != nil:
				a.restoreResult(c, f)
			default:
				a.restoreForm(c, f)
			}
		})
	})
	if !f.open {
		a.closeRestore(f)
	}
}

func (a *app) restoreProgress(c *ui.Context, f *restoreFlow) {
	ui.Text(c, "恢复备份").FontSize(17).Bold().SingleLine()
	a.progressBlock(c, f.op)
}

func (a *app) restoreForm(c *ui.Context, f *restoreFlow) {
	t := c.Theme()
	ui.Text(c, "恢复备份").FontSize(17).Bold().SingleLine()
	if f.failed != "" {
		ui.Text(c, f.failed).FontSize(13).SingleLine().TruncateMiddle().Tooltip(f.failed)
		close := ui.Button(c, "关闭")
		close.OnClick(func() { f.open = false })
		return
	}
	if f.snap == nil {
		ui.Row(c).Padding(12, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c).Label("正在读取备份记录")
			ui.Text(c, "正在读取备份记录…").FontSize(13).TextColor(t.TextMuted)
		})
		return
	}
	snap := f.snap
	ui.Textf(c, "%s 的版本 · %s 个文件 · %s", when(snap.Time), backup.FormatCount(int64(snap.Files)), backup.FormatSize(snap.Size)).
		FontSize(13).TextColor(t.TextMuted).SingleLine()
	ui.Divider(c)

	ui.Text(c, "每个来源恢复到哪里").FontSize(13).Bold().SingleLine()
	for i := range snap.Sources {
		a.targetRow(c, f, i)
	}
	if f.checking {
		ui.Row(c).Padding(4, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c).Label("正在检查目标位置")
			ui.Text(c, "正在检查目标位置…").FontSize(13).TextColor(t.TextMuted)
		})
	} else {
		if len(f.conflicts) > 0 {
			ui.Row(c).Padding(4, 0, 0, 0).Gap(10).AlignItems(ui.Center).Children(func() {
				tile(c, 28, icoAlert, t.Warning)
				ui.Textf(c, "目标位置已经有 %d 个同名的文件", len(f.conflicts)).FontSize(13).Bold().SingleLine()
			})
			ui.RadioGroup(c, func() {
				ui.Radio(c, &f.policy, false, "保留现有文件")
				ui.Radio(c, &f.policy, true, "用备份覆盖")
			})
			// A new policy sets every file to it; the list below is built after.
			if f.applied != f.policy {
				f.applied = f.policy
				for i := range f.overwriteFile {
					f.overwriteFile[i] = f.policy
				}
			}
			rows(c, len(f.conflicts), 4, 210, func(i int) { a.conflictRow(c, f, i) })
			if f.policy {
				ui.Checkbox(c, &f.keepOld, "覆盖之前,把现有文件移到废纸篓")
			}
		}
		if f.same > 0 {
			ui.Checkbox(c, &f.rewrite, fmt.Sprintf("重新写入 %d 个大小和修改时间都没变的文件", f.same)).
				Tooltip("文件内容坏了、大小和时间却没变的时候用")
		}
	}

	ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
		cancel := ui.Button(c, "取消")
		cancel.OnClick(func() { f.open = false })
		start := ui.PrimaryButton(c, "开始恢复")
		start.Disabled(!f.ready()).OnClick(a.startRestore)
	})
}

// targetRow is a source of the snapshot and where it goes: back where it
// came from, to a place chosen for it, or nowhere yet.
func (a *app) targetRow(c *ui.Context, f *restoreFlow, i int) {
	t := c.Theme()
	lk := colorsOf(t)
	src, target, where := f.snap.Sources[i], f.targets[i], f.chosen[i]
	// placed: it goes somewhere else than where it came from, as the paths
	// are on this computer.
	placed := where != "" && where != model.ExpandHome(src.Path)
	unplaced := target.Status == backup.TargetMissing && !placed
	row := ui.Row(c.Key(fmt.Sprint(i))).Padding(8, 10).AlignItems(ui.Center).Gap(10).Radius(10).Background(lk.hover)
	row.Children(func() {
		svg, color := icoFolder, tintFolder
		if i < len(f.kinds) && f.kinds[i] == model.File {
			svg, color = icoFile, tintFile
		}
		tile(c, 30, svg, color)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, filepath.Base(src.Path)).Bold().SingleLine()
			line, ink, tip := "恢复到原位置:"+where, t.TextMuted, where
			switch {
			case placed:
				line = "恢复到:" + where
			case target.Status == backup.TargetCreate:
				line = "原位置现在不存在,会重新创建:" + where
			case unplaced:
				line, ink, tip = "原来的磁盘现在不在,请选择一个位置", t.Warning, "原位置:"+model.ExpandHome(src.Path)
			}
			ui.Text(c, line).FontSize(12).TextColor(ink).SingleLine().TruncateMiddle().Tooltip(tip)
		})
		if unplaced {
			ui.Icon(c, icoAlert).FontSize(14).TextColor(t.Warning)
		}
		change := ui.Button(c, "更改…")
		if unplaced {
			change = ui.PrimaryButton(c, "选择…")
		}
		change.Disabled(a.busy(f.job.ID)).OnClick(func() { a.chooseTarget(i) })
	})
}

// conflictRow is a file that is already where the snapshot would put one.
func (a *app) conflictRow(c *ui.Context, f *restoreFlow, i int) {
	t := c.Theme()
	cf := f.conflicts[i]
	ui.Row(c.Key(cf.Target)).Padding(6, 10).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Checkbox(c, &f.overwriteFile[i], "").Label("用备份覆盖 " + cf.Target)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, cf.Target).FontSize(12).SingleLine().TruncateMiddle().Tooltip(cf.Target)
			ui.Textf(c, "现有 %s · %s    备份 %s · %s", backup.FormatSize(cf.Existing.Size()), ago(cf.Existing.ModTime()),
				backup.FormatSize(cf.Entry.Size), when(cf.Entry.Time())).FontSize(12).TextColor(t.TextMuted).SingleLine()
		})
	})
}

func (a *app) restoreResult(c *ui.Context, f *restoreFlow) {
	t := c.Theme()
	res := f.result
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icoCheck).FontSize(18).TextColor(t.Success)
		ui.Text(c, "恢复完成").FontSize(17).Bold().SingleLine()
	})
	ui.Textf(c, "已恢复 %s 个文件,共 %s。", backup.FormatCount(res.Files), backup.FormatSize(res.Bytes)).FontSize(13)
	if res.Replaced > 0 {
		line := fmt.Sprintf("替换了 %d 个现有文件", res.Replaced)
		if res.Trashed > 0 {
			line += fmt.Sprintf(",其中 %d 个进了废纸篓", res.Trashed)
		}
		if res.TrashFails > 0 {
			line += fmt.Sprintf(",%d 个磁盘不支持废纸篓,已直接覆盖", res.TrashFails)
		}
		ui.Text(c, line+"。").FontSize(13)
	}
	if res.Skipped > 0 {
		ui.Textf(c, "%s 个文件保留原样,没有改动。", backup.FormatCount(res.Skipped)).FontSize(13)
	}
	if len(res.Errors) > 0 {
		ui.Textf(c, "有 %d 项没有恢复成功:", len(res.Errors)).FontSize(13).TextColor(t.Warning).SingleLine()
		ui.Scroll(c).MaxHeight(180).Children(func() {
			for _, e := range res.Errors {
				ui.Text(c, e.Path+": "+e.Message).FontSize(12).SingleLine().TruncateMiddle().Tooltip(e.Path + ": " + e.Message)
			}
		})
	}
	ui.Row(c).Justify(ui.End).Children(func() {
		done := ui.PrimaryButton(c, "完成")
		done.OnClick(func() { f.open = false })
	})
}
