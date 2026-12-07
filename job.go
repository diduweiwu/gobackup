package main

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"ibackup/internal/backup"
	"ibackup/internal/backup/model"
)

// jobPage is the page of a job: the timeline of its work at the top, the
// step of it the user is at, and the button that backs the job up at the
// bottom, which stays there while what is above scrolls.
func (a *app) jobPage(c *ui.Context, job *model.Job) {
	a.watch(job)
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		a.timeline(c, job)
		a.stepPage(c, job)
		a.footer(c, job)
	})
}

// timeline is the row of steps at the top of the page: a node for each,
// the lines between them drawn by the row, the one the user is at in the
// accent and those before it checked off. A click, or the arrows once one
// of them has the focus, goes to a step.
func (a *app) timeline(c *ui.Context, job *model.Job) {
	t := c.Theme()
	tabs := ui.TabsBase(c, &a.jobStep, len(stepNames))
	tabs.List.Padding(14, 28, 2).Gap(0).Children(func() {
		for i, name := range stepNames {
			if i > 0 {
				// The line joins two steps: green once both are in place.
				line := ui.Box(c).Grow(1).Height(2).Margin(0, 10).Background(t.Border).Radius(1)
				if a.stepDone(job, i-1) && (a.stepDone(job, i) || a.jobStep == i) {
					line.Background(t.Success.Alpha(0.55))
				}
			}
			at := a.jobStep == i
			done := !at && a.stepDone(job, i)
			tab := tabs.Tab(i).Padding(6, 10).Gap(8).AlignItems(ui.Center).Radius(8)
			tab.Disabled(a.busy(job.ID))
			if at {
				tab.Current(ui.CurrentStep)
			}
			if tab.Hovered() && !at {
				tab.Background(t.SurfaceHover)
			}
			// What the user is at is the accent; what is in place, even
			// ahead of them, is green; what is still empty is quiet.
			ink := t.TextMuted
			if done {
				ink = t.Success
			} else if at {
				ink = t.Accent
			}
			tab.Children(func() {
				a.stepDot(c, i, done, at)
				label := ui.Text(c, name).FontSize(13).SingleLine().TextColor(ink)
				if at {
					label.FontWeight(600)
				}
			})
		}
	})
}

// stepDot is the node of a step: a check in green once the step's part is
// in place, in the accent at the step the user is at, its number before
// that.
func (a *app) stepDot(c *ui.Context, i int, done, at bool) {
	t := c.Theme()
	fill, ink := t.Border, t.TextMuted
	switch {
	case at:
		fill, ink = t.Accent, t.AccentText
	case done:
		fill, ink = t.Success, t.AccentText
	}
	ui.Box(c).Size(22, 22).Radius(11).Center().Background(fill).Children(func() {
		if at || done {
			ui.Icon(c, icoCheck).FontSize(12).TextColor(ink)
		} else {
			ui.Text(c, fmt.Sprint(i+1)).FontSize(11).Bold().TextColor(ink)
		}
	})
}

// stepDone says whether the step's part of the job is in place, whether
// the user has been there or not: the name is there, something is listed
// to back up, a location is chosen without a conflict, or the job has
// backed up at least once.
func (a *app) stepDone(job *model.Job, i int) bool {
	switch i {
	case stepSources:
		return len(job.Sources) > 0
	case stepDest:
		return job.Dest != "" && len(a.conflicts(job)) == 0
	case stepHistory:
		return a.loaded[job.ID] && len(a.snaps[job.ID]) > 0
	}
	return true // the name of a job is always there
}

// stepPage is the step the timeline shows: one card, as wide as the window
// allows, that scrolls when it is taller than the room above the footer.
func (a *app) stepPage(c *ui.Context, job *model.Job) {
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(12, 28, 20).Gap(14).Children(func() {
			if a.report != nil && a.report.jobID == job.ID {
				a.reportCard(c, a.report)
			}
			switch a.jobStep {
			case stepName:
				a.nameCard(c, job)
			case stepSources:
				a.sourcesCard(c, job)
			case stepDest:
				a.destCard(c, job)
			case stepHistory:
				a.historyCard(c, job)
			}
		})
	})
}

// nameCard is the name of the job, to change, and how it has stood until
// now: when it was last backed up, and what its versions hold.
func (a *app) nameCard(c *ui.Context, job *model.Job) {
	t := c.Theme()
	snaps := a.snaps[job.ID]
	var latest *model.Snapshot
	if len(snaps) > 0 {
		latest = snaps[len(snaps)-1]
	}
	card(c, colorsOf(t)).Padding(22, 24).Gap(12).Children(func() {
		if a.renaming == job.ID {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				tile(c, 44, icoShield, t.Accent)
				input := ui.TextInput(c, &job.Name).AutoFocus()
				if input.Submitted() {
					a.keepName(job)
				}
				done := textButton(c, icoCheck, "完成")
				done.OnClick(func() { a.keepName(job) })
				cancel := iconButton(c, icoClose, "取消重命名")
				cancel.OnClick(func() { a.cancelName(job) })
			})
			ui.Text(c, "按回车保存;名字会跟着备份一起记下来;在另一台电脑上导入这个任务,看到的还是它。").FontSize(13).TextColor(t.TextMuted)
		} else {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				tile(c, 44, icoShield, t.Accent)
				ui.EditableText(c, &job.Name).FontSize(21).Bold().OnChange(func() { a.rename(job) })
				pencil := iconButton(c, icoPencil, "重命名")
				pencil.OnClick(func() { a.editName(job) })
			})
			ui.Text(c, "点旁边的笔改名字;名字会跟着备份一起记下来;在另一台电脑上导入这个任务,看到的还是它。").FontSize(13).TextColor(t.TextMuted)
		}
		if latest != nil && a.ops[job.ID] == nil {
			ui.Row(c).Padding(6, 0, 0).Gap(28).AlignItems(ui.Center).Children(func() {
				stat(c, backup.FormatCount(int64(len(snaps))), "个版本")
				stat(c, backup.FormatCount(int64(latest.Files)), "个文件")
				stat(c, backup.FormatSize(latest.Size), "已备份")
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icoHistory).FontSize(13).TextColor(t.TextMuted)
					ui.Text(c, "上次备份在 "+ago(latest.Time)).FontSize(12).TextColor(t.TextMuted).SingleLine()
				})
			})
		}
	})
}

// reportCard shows what went wrong, or what was left out, until it is closed.
func (a *app) reportCard(c *ui.Context, r *report) {
	t := c.Theme()
	color := t.Danger
	if r.kind == "warning" {
		color = t.Warning
	}
	lk := look{card: color.Alpha(0.09), line: color.Alpha(0.28), hover: color.Alpha(0.14)}
	card(c, lk).Padding(14, 16).Gap(6).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icoAlert).FontSize(16).TextColor(color)
			ui.Text(c, r.title).Bold().Grow(1).MinWidth(0).SingleLine()
			close := iconButton(c, icoClose, "关闭")
			close.OnClick(func() { a.report = nil })
		})
		for _, line := range r.lines {
			ui.Text(c, line).FontSize(12).SingleLine().TruncateMiddle().Tooltip(line)
		}
	})
}

// progressBlock shows how far a backup or a restore has got, and cancels it.
func (a *app) progressBlock(c *ui.Context, op *operation) {
	t := c.Theme()
	u := backup.Update{Phase: backup.PhaseScan}
	if p := op.update.Load(); p != nil {
		u = *p
	}
	title := map[backup.Phase]string{
		backup.PhaseScan: "正在查看文件", backup.PhaseCopy: "正在写入", backup.PhaseFinish: "正在收尾",
	}[u.Phase]
	if op.kind == "restore" {
		title = "正在恢复"
	}
	known := u.TotalBytes > 0
	ui.Column(c).Grow(1).MinWidth(0).Gap(7).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(13).Bold().SingleLine().Grow(1)
			if known {
				ui.Textf(c, "%.0f%%", u.Fraction()*100).FontSize(13).Bold()
			}
		})
		value := -1.0
		if known {
			value = u.Fraction()
		}
		ui.Progress(c, value).Label(title)
		if known {
			ui.Textf(c, "%s / %s · %s / %s 个文件", backup.FormatSize(u.Bytes), backup.FormatSize(u.TotalBytes),
				backup.FormatCount(u.Files), backup.FormatCount(u.TotalFiles)).FontSize(12).TextColor(t.TextMuted).SingleLine()
		} else {
			ui.Textf(c, "已查看 %s 个文件", backup.FormatCount(u.Files)).FontSize(12).TextColor(t.TextMuted).SingleLine()
		}
		if u.Path != "" {
			ui.Text(c, u.Path).FontSize(12).TextColor(t.TextMuted).SingleLine().TruncateMiddle()
		}
		ui.Row(c).Children(func() {
			if ui.Button(c, "取消").Clicked() {
				op.cancel()
			}
		})
	})
}

// sourcesCard lists what the job backs up, each by the path it has, and
// takes what is dropped on it.
func (a *app) sourcesCard(c *ui.Context, job *model.Job) {
	t := c.Theme()
	lk := colorsOf(t)
	busy := a.busy(job.ID)
	overlaps := a.conflicts(job)
	card(c, lk).Children(func() {
		ui.Row(c).Padding(16, 20, 12).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "备份内容").FontSize(15).Bold().SingleLine()
			ui.Textf(c, "%d 项", len(job.Sources)).FontSize(12).TextColor(t.TextMuted).SingleLine()
			ui.Spacer(c)
			addFolder := textButton(c, icoFolderAdd, "添加文件夹")
			addFolder.Disabled(busy).OnClick(func() { a.pickSources(job, false) })
			addFile := textButton(c, icoFileAdd, "添加文件")
			addFile.Disabled(busy).OnClick(func() { a.pickSources(job, true) })
		})
		if len(overlaps) > 0 {
			ui.Row(c).Margin(0, 12).Padding(8, 12).Gap(8).AlignItems(ui.Center).Radius(8).
				Background(t.Danger.Alpha(0.09)).Children(func() {
				ui.Icon(c, icoAlert).FontSize(14).TextColor(t.Danger)
				ui.Text(c, overlaps[0].String()+",备份没法进行。换个备份位置,或移除这一项。").
					FontSize(12).TextColor(t.Danger).Grow(1).MinWidth(0)
			})
		}
		zone := ui.Column(c).Padding(0, 10, 10).Gap(2).Radius(10)
		if zone.FileDragOver() {
			zone.Background(t.Accent.Alpha(0.08))
		}
		if files := zone.DroppedFiles(); files != nil {
			a.addSources(job, files)
		}
		zone.Children(func() {
			for i := range job.Sources {
				a.sourceRow(c, job, i, busy)
			}
			if len(job.Sources) == 0 {
				ui.Row(c).Padding(24, 12).Justify(ui.Center).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icoFolderAdd).FontSize(18).TextColor(t.TextMuted)
					ui.Text(c, "把文件或文件夹拖到这里,或点右上角的按钮添加").FontSize(13).TextColor(t.TextMuted).SingleLine()
				})
			}
		})
	})
}

// sourceRow is one file or folder the job backs up.
func (a *app) sourceRow(c *ui.Context, job *model.Job, i int, busy bool) {
	src := job.Sources[i]
	t := c.Theme()
	lk := colorsOf(t)
	m, measured := a.measures[src.Path]
	svg, color := icoFile, tintFile
	if m.folder {
		svg, color = icoFolder, tintFolder
	}
	row := ui.Row(c.Key(src.Path)).Padding(10, 12).AlignItems(ui.Center).Gap(12).Radius(10)
	if row.Hovered() {
		row.Background(lk.hover)
	}
	row.ContextMenu(func(menu *ui.Menu) {
		if menu.Item("在文件管理器中查看").Disabled(!measured || !m.exists).Chosen() {
			a.svc.reveal(src.Path)
		}
	})
	row.Children(func() {
		tile(c, 32, svg, color)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, filepath.Base(src.Path)).SingleLine()
			ui.Text(c, filepath.Dir(src.Path)).FontSize(12).TextColor(t.TextMuted).SingleLine().TruncateMiddle().Tooltip(filepath.Dir(src.Path))
		})
		if measured {
			if !m.exists {
				ui.Badge(c, "原位置不存在").Background(t.Danger.Alpha(0.14)).TextColor(t.Danger)
			} else {
				ui.Textf(c, "%s · %s 个文件", backup.FormatSize(m.size), backup.FormatCount(m.files)).
					FontSize(12).TextColor(t.TextMuted).SingleLine()
			}
		}
		remove := iconButton(c, icoClose, "移除 "+filepath.Base(src.Path))
		remove.Disabled(busy).OnClick(func() { a.removeSource(job, src.Path) })
	})
}

// destCard says where the job keeps its backups, and how much room is left
// there, and whether they are written compressed.
func (a *app) destCard(c *ui.Context, job *model.Job) {
	t := c.Theme()
	lk := colorsOf(t)
	d, known := a.disks[job.ID]
	card(c, lk).Padding(16, 20).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			tile(c, 36, icoDisk, tintDisk)
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "备份位置").FontSize(15).Bold().SingleLine()
					if known && !d.there && !d.at.IsZero() {
						ui.Badge(c, "磁盘未连接").Background(t.Danger.Alpha(0.14)).TextColor(t.Danger)
					}
				})
				if job.Dest == "" {
					ui.Text(c, "还没有选择。可以选移动硬盘、U 盘,或电脑上的任意文件夹。").FontSize(12).TextColor(t.TextMuted)
				} else {
					ui.Text(c, job.Dest).FontSize(12).TextColor(t.TextMuted).SingleLine().TruncateMiddle().Tooltip(model.ExpandHome(job.Dest))
					if known && d.there {
						room := fmt.Sprintf("可用 %s,共 %s", backup.FormatSize(d.free), backup.FormatSize(d.total))
						if d.volume != "" {
							room = d.volume + diskNote(d) + " · " + room
						}
						ui.Text(c, room).FontSize(12).TextColor(t.TextMuted).SingleLine().TruncateMiddle()
					}
				}
			})
			change := ui.Button(c, "更改…")
			change.OnClick(func() { a.dest = &destPicker{job: job, open: true} })
			if job.Dest != "" {
				reveal := iconButton(c, icoFolderOpen, "在文件管理器中查看")
				reveal.Disabled(!known || !d.there).OnClick(func() { a.svc.reveal(model.ExpandHome(job.Dest)) })
			}
		})
		// How the backups are written, which the disk keeps for the job.
		ui.Row(c).Padding(0, 0, 0, 48).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Checkbox(c, &job.Compress, "压缩备份").
				Disabled(a.busy(job.ID)).
				Tooltip("备份的文件在盘上以压缩形式存放,省空间;照片、视频等本来就在压缩的内容不会再小。打开开关前的旧备份不受影响。").
				OnChange(func() { a.saved(a.store.Put(job)) })
			ui.Text(c, "写在盘上省空间,备份和恢复时略慢。").FontSize(12).TextColor(t.TextMuted).SingleLine()
		})
	})
}

// diskNote writes a disk's file system after its name: " (ExFAT)".
func diskNote(d diskInfo) string {
	if d.fileSystem == "" {
		return ""
	}
	return " (" + d.fileSystem + ")"
}

// historyCard lists the job's versions, newest first.
func (a *app) historyCard(c *ui.Context, job *model.Job) {
	t := c.Theme()
	lk := colorsOf(t)
	snaps := a.snaps[job.ID]
	card(c, lk).Children(func() {
		ui.Row(c).Padding(16, 20, 12).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "备份记录").FontSize(15).Bold().SingleLine()
			if st, ok := a.stats[job.ID]; ok && st.Bytes > 0 {
				ui.Textf(c, "占用 %s", backup.FormatSize(st.Bytes)).FontSize(12).TextColor(t.TextMuted).SingleLine()
			}
			ui.Spacer(c)
			clean := textButton(c, icoEraser, "清理空间")
			clean.Disabled(len(snaps) == 0 || a.busy(job.ID)).Tooltip("删除不再被任何版本使用的文件")
			clean.OnClick(func() { a.askPrune(job) })
		})
		switch {
		case !a.loaded[job.ID]:
			ui.Row(c).Padding(12, 20, 16).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Label("正在读取备份记录")
				ui.Text(c, "正在读取…").FontSize(13).TextColor(t.TextMuted)
			})
		case len(snaps) == 0:
			ui.Row(c).Padding(12, 20, 18).Children(func() {
				ui.Text(c, "还没有备份记录。每次备份都会在这里留下一个可以恢复的版本。").FontSize(13).TextColor(t.TextMuted)
			})
		default:
			rows(c, len(snaps), 8, 460, func(i int) {
				a.snapshotRow(c, job, snaps[len(snaps)-1-i], i == 0)
			})
			ui.Box(c).Height(8).Shrink(0)
		}
	})
}

// snapshotRow is one version in the history.
func (a *app) snapshotRow(c *ui.Context, job *model.Job, snap *model.Snapshot, newest bool) {
	t := c.Theme()
	lk := colorsOf(t)
	row := ui.Row(c.Key(snap.ID)).Padding(10, 20).AlignItems(ui.Center).Gap(12)
	if row.Hovered() {
		row.Background(lk.hover)
	}
	row.Children(func() {
		tile(c, 30, icoHistory, tintHistory)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, when(snap.Time)).Bold().SingleLine()
				if newest {
					ui.Badge(c, "最新").Background(t.Success.Alpha(0.15)).TextColor(t.Success)
				}
				if snap.Host != model.Hostname() {
					ui.Text(c, "来自 "+snap.Host).FontSize(12).TextColor(t.TextMuted).SingleLine()
				}
			})
			ui.Textf(c, "%s 个文件 · %s · 新增 %s · 用时 %s", backup.FormatCount(int64(snap.Files)), backup.FormatSize(snap.Size),
				backup.FormatSize(snap.NewSize), took(snap.Duration)).FontSize(12).TextColor(t.TextMuted).SingleLine()
			if snap.Warnings > 0 {
				ui.Textf(c, "%d 项没有备份成功", snap.Warnings).FontSize(12).TextColor(t.Warning).SingleLine()
			}
		})
		open := iconButton(c, icoFolderOpen, "在文件管理器中查看备份")
		if d, known := a.disks[job.ID]; !known || !d.there {
			open.Disabled(true).Tooltip("备份磁盘现在不在")
		} else {
			open.OnClick(func() { a.svc.reveal(job.Repo()) })
		}
		restore := ui.Button(c, "恢复…")
		restore.Disabled(a.busy(job.ID)).OnClick(func() { a.openRestore(job, snap) })
		del := iconButton(c, icoTrash, "删除这个版本")
		del.Disabled(a.busy(job.ID)).OnClick(func() { a.askDeleteSnapshot(job, snap) })
	})
}

// footer is the bar at the bottom of the page, out of the scroll above it:
// why a backup cannot start yet, and the button that starts one, centered,
// or how far it has got.
func (a *app) footer(c *ui.Context, job *model.Job) {
	t := c.Theme()
	op := a.ops[job.ID]
	overlaps := a.conflicts(job)
	ready := len(job.Sources) > 0 && job.Dest != "" && len(overlaps) == 0
	ui.Column(c).Shrink(0).Padding(10, 28, 14).Gap(8).
		Border(1, t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
		if op != nil {
			ui.Row(c).Children(func() { a.progressBlock(c, op) })
			return
		}
		var line string
		switch {
		case overlaps != nil:
			line = "备份位置和备份内容冲突,改一下再备份"
		case len(job.Sources) == 0:
			line = "先在「内容列表」里添加要备份的文件或文件夹"
		case job.Dest == "":
			line = "再到「备份位置」里选一个,比如移动硬盘或 U 盘"
		}
		if line != "" {
			ui.Text(c, line).FontSize(13).TextColor(t.TextMuted).SingleLine().TruncateMiddle().TextAlign(ui.Center)
		}
		// The button that backs the job up, big enough to find at once,
		// centered under the words above it.
		ui.Row(c).Justify(ui.Center).Children(func() {
			run := ui.PrimaryButton(c, "").Disabled(!ready).Tooltip("把 " + job.Name + " 现在备份一次").
				Padding(11, 28).Cursor(ui.CursorPointer)
			run.OnClick(func() { a.startBackup(job) })
			run.Children(func() {
				ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icoShield).FontSize(18)
					ui.Text(c, "立即备份").FontSize(16).Bold().SingleLine()
				})
			})
		})
	})
}

// took writes a duration in seconds: "12 秒", "3 分 5 秒".
func took(seconds float64) string {
	s := int(seconds + 0.5)
	if s < 60 {
		return fmt.Sprintf("%d 秒", s)
	}
	return fmt.Sprintf("%d 分 %d 秒", s/60, s%60)
}
