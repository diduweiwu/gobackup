package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"

	"ibackup/internal/store"
	"ibackup/internal/volumes"
)

func main() {
	// 在线检查新版本、下载安装更新的窗口(native.Plugin 用原生界面画,
	// 不需要 WebView)。要在 App.Run 之前注册。
	mygo.Use(native.Plugin)
	if !mygo.App.RequestSingleInstanceLock() {
		return // the instance that runs takes over
	}
	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	// The lists are one database file. IBACKUP_DATA keeps it elsewhere, as a
	// portable copy of the app does.
	database := filepath.Join(dataDir, "jobs.db")
	if dir := os.Getenv("IBACKUP_DATA"); dir != "" {
		database = filepath.Join(dir, "jobs.db")
	}
	st, err := store.Open(database)
	if err != nil {
		log.Fatal(err)
	}

	a := newApp(st)
	// What a list exported by the app is: a file dialog shows only those.
	var lists = []mygo.FileFilter{{Name: "GoBackup 备份列表", Extensions: []string{store.ExportExt[1:]}}}
	a.svc = services{
		pickFiles: func() []string {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: a.win, Title: "选择要备份的文件", Multiple: true, ButtonLabel: "添加", ShowHiddenFiles: true,
			})
			if err != nil || len(paths) == 0 {
				return nil
			}
			return paths
		},
		pickFolder: func(title string) (string, bool) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: a.win, Title: title, Directory: true, CreateDirectories: true, ButtonLabel: "选择", ShowHiddenFiles: true,
			})
			if err != nil || len(paths) == 0 {
				return "", false
			}
			return paths[0], true
		},
		pickSave: func(title, name string) (string, bool) {
			// The name is suggested in the user's Documents.
			if dir, err := mygo.App.Path(mygo.PathDocuments); err == nil {
				name = filepath.Join(dir, name)
			}
			path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent: a.win, Title: title, DefaultPath: name, ButtonLabel: "导出", Filters: lists,
			})
			if err != nil || path == "" {
				return "", false
			}
			return path, true
		},
		pickFile: func(title string) (string, bool) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: a.win, Title: title, ButtonLabel: "导入", Filters: lists, ShowHiddenFiles: true,
			})
			if err != nil || len(paths) == 0 {
				return "", false
			}
			return paths[0], true
		},
		reveal:        mygo.Shell.ShowItemInFolder,
		trash:         mygo.Shell.TrashItem,
		listVolumes:   volumes.List,
		setAppearance: mygo.Theme.SetSource,
		appVersion:    mygo.App.Version,
		dataPath:      st.Path,
	}
	mygo.Theme.SetSource(mygo.ThemeSource(st.Settings().Appearance))

	mygo.App.OnSecondInstance(func([]string, string) { a.focus() })
	mygo.App.OnDidBecomeActive(func() { a.loadVolumes() })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { st.Close() })
	// The Dock keeps a macOS app once its last window closed.
	mygo.App.OnWindowAllClosed(func() {
		if runtime.GOOS != "darwin" {
			mygo.App.Quit()
		}
	})
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			// 应用菜单:RoleAppMenu 的默认项是固定的,插不进「检查更新」,
			// 所以把默认项照 roleSubmenu 摆一遍,把「检查更新…」放在「关于」
			// 后面,这是 macOS 应用放它的地方。
			{Label: "GoBackup", Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleAbout},
				updater.MenuItem(),
				{Type: mygo.MenuItemSeparator},
				{Role: mygo.RoleServices},
				{Type: mygo.MenuItemSeparator},
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				{Type: mygo.MenuItemSeparator},
				{Role: mygo.RoleQuit},
			}},
			{Label: "任务", Submenu: []*mygo.MenuItem{
				{Label: "新建备份任务", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) { a.post(a.newJob) }},
				{Label: "立即备份", Accelerator: "CmdOrCtrl+B", Click: func(*mygo.MenuItem, *mygo.Window) { a.post(a.backupShown) }},
				{Type: mygo.MenuItemSeparator},
				{Label: "导出备份列表…", Click: func(*mygo.MenuItem, *mygo.Window) { a.post(a.exportList) }},
				{Label: "导入备份列表…", Click: func(*mygo.MenuItem, *mygo.Window) { a.post(a.importList) }},
				{Label: "从备份盘导入…", Click: func(*mygo.MenuItem, *mygo.Window) { a.post(a.importFromDisk) }},
			}},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleWindowMenu},
		}))
		opts := mygo.WindowOptions{
			Title:     "GoBackup",
			Width:     1120,
			Height:    760,
			MinWidth:  820,
			MinHeight: 560,
			// The window controls sit over the sidebar, as a macOS app's do,
			// on a material that shows what is behind the window.
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			Vibrancy:        mygo.VibrancySidebar,
			AutoHideMenuBar: true,
			StateKey:        "main",
			Content:         ui.View(a.view),
		}
		windowTweak(&opts)
		a.win = mygo.NewWindow(opts)
		a.win.OnClose(a.closing)
		a.loadVolumes()
		a.refreshAll()
		afterWindow(a)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
