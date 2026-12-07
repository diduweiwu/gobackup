package main

import (
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
)

// welcomePage is what the window shows before there is a job.
func (a *app) welcomePage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(14).Children(func() {
		tile(c, 88, icoShield, t.Accent)
		ui.Text(c, "把重要的文件,原样备份").FontSize(26).Bold().TextAlign(ui.Center)
		ui.Text(c, "选择文件或文件夹,备份到移动硬盘或 U 盘。需要的时候,它们会恢复到原来的位置。").
			FontSize(14).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(400)
		ui.Row(c).Gap(10).Margin(0, 0, 0, 6).Children(func() {
			create := ui.PrimaryButton(c, "新建备份任务")
			create.OnClick(a.newJob)
			imported := ui.Button(c, "从备份盘导入")
			imported.OnClick(a.importFromDisk)
		})
	})
}

// settingsPage has the look of the app, where it keeps its lists and how to
// take them to another computer, and what the app is.
func (a *app) settingsPage(c *ui.Context) {
	t := c.Theme()
	lk := colorsOf(t)
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).MaxWidth(680).Margin(0, ui.Auto).Padding(20, 28, 44).Gap(16).Children(func() {
			card(c, lk).Padding(18, 20).Gap(14).Children(func() {
				ui.Text(c, "外观").FontSize(15).Bold().SingleLine()
				ui.Row(c).AlignItems(ui.Center).Gap(16).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, "浅色、深色,或跟随系统").SingleLine()
						ui.Text(c, "跟随系统时,会随系统的浅色、深色模式自动切换。").
							FontSize(12).TextColor(t.TextMuted)
					})
					// The look of the app, as a switcher of one's own: what
					// is chosen shows in the accent, on a track that stands
					// out of the card.
					seg := ui.SegmentedBase(c.Key("appearance"), &a.appearance, 3)
					seg.Track.Background(t.SurfaceHover).Radius(8).Padding(2).Children(func() {
						for i, name := range []string{"浅色", "深色", "跟随系统"} {
							s := seg.Segment(i).Padding(5, 14).Radius(6)
							switch {
							case i == a.appearance:
								s.Background(t.Accent).TextColor(t.AccentText).FontWeight(600)
							case s.Hovered():
								s.Background(t.Surface)
							}
							s.Children(func() { ui.Text(c, name).SingleLine() })
						}
					})
					seg.Track.FillEqually().Width(250).Shrink(0)
					seg.Track.OnChange(func() { a.setAppearance(a.appearance) })
				})
			})
			card(c, lk).Padding(18, 20).Gap(12).Children(func() {
				ui.Text(c, "备份列表").FontSize(15).Bold().SingleLine()
				if p := a.dataPath(); p != "" {
					a.aboutRow(c, "文件", p)
				}
				ui.Text(c, "导出的文件里有全部任务,和它们各自备份的内容与位置。在另一台电脑上「导入」,就把任务加进那里的列表。").
					FontSize(12).TextColor(t.TextMuted)
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					exported := ui.Button(c, "导出…")
					exported.OnClick(a.exportList)
					from := ui.Button(c, "导入…")
					from.OnClick(a.importList)
				})
			})
		})
	})
}

// aboutPage is what the app is: its version, and how a backup is kept.
func (a *app) aboutPage(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).MaxWidth(680).Margin(0, ui.Auto).Padding(20, 28, 44).Gap(16).Children(func() {
			card(c, colorsOf(t)).Padding(18, 20).Gap(14).Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					tile(c, 44, icoShield, t.Accent)
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, "GoBackup").FontSize(17).Bold().SingleLine()
						ui.Text(c, a.version()).FontSize(13).TextColor(t.TextMuted).SingleLine()
					})
					// 「检查更新」打开更新窗口:它自己会说出检查的结果、
					// 新版本的说明,并带进度条下载安装。开发版没有更新
					// 可言,窗口也会说明这一点。
					ui.Column(c).Grow(1).Children(func() {})
					check := ui.Button(c, "检查更新")
					check.OnClick(func() { updater.CheckForUpdates() })
				})
				ui.Divider(c)
				for _, line := range []struct{ what, how string }{
					{"每次备份是一个版本", "记录每个文件当时所在的位置;需要的时候恢复回原处。"},
					{"相同的内容只存一份", "在备份盘上按内容存放,所以反复备份不会重复占用空间。"},
					{"备份列表能带走", "导出成一个文件在另一台电脑上导入;插上备份盘也能把任务找回来。"},
				} {
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, line.what).FontSize(13).Bold().SingleLine()
						ui.Text(c, line.how).FontSize(12).TextColor(t.TextMuted)
					})
				}
			})
		})
	})
}

func (a *app) aboutRow(c *ui.Context, name, value string) {
	t := c.Theme()
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, name).FontSize(13).TextColor(t.TextMuted).Width(72).SingleLine()
		ui.Text(c, value).FontSize(13).Grow(1).MinWidth(0).SingleLine().TruncateMiddle().Tooltip(value)
	})
}

// version is the app's, as its build wrote it.
func (a *app) version() string {
	if a.svc.appVersion != nil {
		if v := a.svc.appVersion(); v != "" {
			return "v" + v
		}
	}
	return "开发版"
}

// dataPath is where the app keeps its lists.
func (a *app) dataPath() string {
	if a.svc.dataPath != nil {
		return a.svc.dataPath()
	}
	return ""
}
