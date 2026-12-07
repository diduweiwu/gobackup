package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"ibackup/internal/backup/model"
)

// The window's measures, in DIPs.
const (
	sidebarWidth   = 232.0
	titleBarHeight = 52.0
)

// look holds the colors the view draws its own elements with, which the
// theme does not name: cards, their edges, and a row under the pointer.
type look struct {
	card, line, hover ui.Color
}

// colorsOf gives the look for a theme: cards stand out from the window.
func colorsOf(t *ui.Theme) look {
	if t.Dark {
		return look{card: ui.Hex("#26262b"), line: ui.Hex("#36363c"), hover: ui.Hex("#303036")}
	}
	return look{card: ui.Hex("#ffffff"), line: ui.Hex("#e6e6ea"), hover: ui.Hex("#f5f5f7")}
}

// The colors of the icon tiles, one for each kind of thing.
var (
	tintFolder  = ui.Hex("#f59e0b")
	tintFile    = ui.Hex("#3b82f6")
	tintDisk    = ui.Hex("#14b8a6")
	tintHistory = ui.Hex("#8b5cf6")
)

// theme takes the theme that follows the desktop and gives the window the
// app's own look: a gray window behind cards.
func theme(c *ui.Context) {
	t := *c.Theme()
	t.Radius = 10
	if t.Dark {
		t.Background = ui.Hex("#1b1b1f")
	} else {
		t.Background = ui.Hex("#f1f1f4")
	}
	c.SetTheme(&t)
}

// view builds the window: a sidebar of the jobs, and the page chosen in it.
func (a *app) view(c *ui.Context) {
	theme(c)
	t := c.Theme()
	// Where the window shows a material, the view draws no background over it.
	vibrant := c.Vibrancy()
	if vibrant {
		c.Root().Background(ui.Transparent)
	}
	bar := c.TitleBar()
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c, vibrant, bar)
		ui.Box(c).Width(1).Shrink(0).Background(t.Border)
		a.content(c, bar)
	})
	for _, m := range a.toasts {
		c.Toast(m)
	}
	a.toasts = nil
	a.overlays(c)
}

// sidebar lists the jobs under the window controls, with the settings last.
func (a *app) sidebar(c *ui.Context, vibrant bool, bar ui.TitleBar) {
	t := c.Theme()
	side := ui.Column(c).Width(sidebarWidth).Shrink(0)
	if !vibrant {
		side.Background(t.Surface)
	}
	side.Children(func() {
		// The window controls sit over the top of the sidebar: the title
		// keeps their height, so it lines up with them.
		sys := bar.Height
		if sys <= 0 {
			sys = 28
		}
		left, right := bar.Left+14, bar.Right+14
		if bar.Left == 0 {
			left = 18
		}
		if bar.Right == 0 {
			right = 14
		}
		ui.Row(c).Height(titleBarHeight).Shrink(0).AlignItems(ui.Start).Padding(0, right, 0, left).DragWindow().Children(func() {
			ui.Row(c).Height(sys).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "GoBackup").FontSize(15).Bold().SingleLine()
				ui.Spacer(c)
				add := iconButton(c, icoAdd, "新建备份任务")
				add.OnClick(a.newJob)
			})
		})
		choice := a.page
		list := ui.Sidebar(c, &choice, func() {
			ui.SidebarSection(c, "备份任务", nil, func() {
				for _, j := range a.store.Jobs() {
					item := ui.SidebarItem(c, j.ID, icoArchive, j.Name)
					if a.needsAttention(j.ID) {
						item.Children(func() {
							ui.Badge(c, "!").Background(t.Warning.Alpha(0.2)).TextColor(t.Warning)
						})
					} else if snaps := a.snaps[j.ID]; len(snaps) > 0 {
						// When it was last backed up, as a source list shows a count.
						item.Children(func() {
							ui.Text(c, ago(snaps[len(snaps)-1].Time)).FontSize(11).TextColor(t.TextMuted).SingleLine()
						})
					}
				}
			})
			ui.SidebarSection(c, "更多", nil, func() {
				ui.SidebarItem(c, pageSettings, icoSettings, "设置")
				ui.SidebarItem(c, pageAbout, icoInfo, "关于")
			})
		}).Grow(1)
		if vibrant {
			list.Background(ui.Transparent)
		}
		if list.Changed() {
			a.page = choice
		}
	})
}

// content is the page the sidebar chose, under a title bar of its own.
func (a *app) content(c *ui.Context, bar ui.TitleBar) {
	t := c.Theme()
	lk := colorsOf(t)
	page := a.page
	job := a.shownJob()
	title := ""
	switch page {
	case pageSettings:
		title = "设置"
	case pageAbout:
		title = "关于"
	default:
		if job != nil {
			title = job.Name
		}
	}
	aPage := page == pageSettings || page == pageAbout
	right := bar.Right + 20
	if bar.Right == 0 {
		right = 28
	}
	ui.Column(c).Grow(1).MinWidth(0).Background(t.Background).Children(func() {
		// The title sits in a tag, centered in the height of the bar, under
		// a line that parts it from the page; the row drags the window.
		ui.Row(c).Height(titleBarHeight).Shrink(0).AlignItems(ui.Center).Padding(0, right, 0, 20).
			Border(1, lk.line).BorderWidth(0, 0, 1, 0).DragWindow().Children(func() {
			if title != "" {
				tag := ui.Row(c).Padding(5, 16).Radius(10).Background(lk.card).Border(1, lk.line)
				if tag.Hovered() {
					tag.Background(lk.hover)
				}
				tag.Children(func() {
					ui.Text(c, title).FontSize(17).Bold().SingleLine().MaxWidth(420).TruncateMiddle().Tooltip(title)
				})
			}
			ui.Spacer(c)
			if !aPage && job != nil {
				more := iconButton(c, icoMore, "更多操作")
				more.Menu(func(m *ui.Menu) {
					if m.Item("在文件管理器中查看").Disabled(job.Dest == "").Chosen() {
						a.svc.reveal(model.ExpandHome(job.Dest))
					}
					m.Separator()
					if m.Item("移除任务…").Danger().Chosen() {
						a.askRemove(job)
					}
				})
			}
		})
		switch {
		case page == pageSettings:
			a.settingsPage(c)
		case page == pageAbout:
			a.aboutPage(c)
		case job != nil:
			a.jobPage(c, job)
		default:
			a.welcomePage(c)
		}
	})
}

// ---- pieces the pages share ----

// card is a rounded panel of a page.
func card(c *ui.Context, lk look) ui.Element {
	return ui.Column(c).Radius(14).Background(lk.card).Border(1, lk.line)
}

// tile is a rounded square washed with a color, with an icon of it.
func tile(c *ui.Context, size float32, svg *ui.SVG, color ui.Color) ui.Element {
	wash := color
	if c.Theme().Dark {
		wash = color.Mix(ui.RGB(255, 255, 255), 0.4)
	}
	e := ui.Box(c).Size(size, size).Radius(size * 0.3).Center().Background(wash.Alpha(0.15))
	e.Children(func() { ui.Icon(c, svg).FontSize(size * 0.5).TextColor(wash) })
	return e
}

// rows lists n rows built by row. A List is as high as its rows only a
// frame after it builds them, so one that just opened, as in a dialog,
// would show its rows cut until another frame came: few rows are plain
// rows, as tall as their content in the frame they appear, and many are a
// List height DIPs high, which builds only those in view.
func rows(c *ui.Context, n, few int, height float32, row func(int)) {
	if n <= few {
		ui.Column(c).Children(func() {
			for i := range n {
				row(i)
			}
		})
		return
	}
	ui.List(c, nil, n, row).Height(height)
}

// iconButton is a button showing an icon alone, named for what it does.
func iconButton(c *ui.Context, svg *ui.SVG, label string) ui.Element {
	b := ui.Button(c, "").Label(label).Tooltip(label).Padding(7)
	b.Children(func() { ui.Icon(c, svg).FontSize(14) })
	return b
}

// textButton is a button with an icon before its label.
func textButton(c *ui.Context, svg *ui.SVG, label string) ui.Element {
	b := ui.Button(c, "")
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, svg).FontSize(14)
			ui.Text(c, label).SingleLine()
		})
	})
	return b
}

// stat is a number in large type, with what it counts after it.
func stat(c *ui.Context, value, label string) {
	ui.Row(c).Gap(5).AlignItems(ui.Baseline).Children(func() {
		ui.Text(c, value).FontSize(17).Bold().SingleLine()
		ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine()
	})
}

// when writes a time as a list shows it: "12月6日 周六 20:30".
func when(t time.Time) string {
	t = t.Local()
	clock := t.Format("15:04")
	if t.Year() != time.Now().Year() {
		return fmt.Sprintf("%d年%d月%d日 %s", t.Year(), int(t.Month()), t.Day(), clock)
	}
	week := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[t.Weekday()]
	return fmt.Sprintf("%d月%d日 %s %s", int(t.Month()), t.Day(), week, clock)
}

// ago writes how long ago a time was: "刚刚", "5 分钟前", "3 小时前".
func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	}
	return when(t)
}
