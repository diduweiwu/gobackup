package main

import (
	"fmt"
	"path/filepath"
	"time"

	"ibackup/internal/backup"
	"ibackup/internal/store"
)

// ---- the lists on another computer ----

// exportList asks where to write the backup lists, and writes them to one
// file, to import on another computer.
func (a *app) exportList() {
	if len(a.store.Jobs()) == 0 {
		a.toast("还没有可以导出的任务")
		return
	}
	name := "GoBackup 备份列表 " + time.Now().Format("2006-01-02") + store.ExportExt
	a.go_(func() {
		path, ok := a.svc.pickSave("导出备份列表", name)
		if !ok {
			return
		}
		if filepath.Ext(path) == "" {
			path += store.ExportExt
		}
		err := a.store.Export(path)
		a.post(func() {
			if err != nil {
				a.toastErr(err)
				return
			}
			a.toast(fmt.Sprintf("导出了 %d 个任务", len(a.store.Jobs())))
		})
	})
}

// importList asks for a file an export wrote, and adds the jobs in it.
func (a *app) importList() {
	a.go_(func() {
		path, ok := a.svc.pickFile("选择导出的备份列表")
		if !ok {
			return
		}
		a.post(func() {
			// What comes is added after the jobs there are.
			before := len(a.store.Jobs())
			added, there, err := a.store.Import(path)
			if err != nil {
				a.toastErr(err)
				return
			}
			first := ""
			if len(a.store.Jobs()) > before {
				first = a.store.Jobs()[before].ID
			}
			a.imported(added, there, first, "这个文件里没有任务")
		})
	})
}

// importFromDisk asks for a backup disk, and adds the jobs it finds on it.
// Every job keeps a description of itself on its disk, so that the disk
// tells what is on it.
func (a *app) importFromDisk() {
	a.go_(func() {
		folder, ok := a.svc.pickFolder("选择备份磁盘,或备份所在的文件夹")
		if !ok {
			return
		}
		found, err := backup.FindJobs(folder)
		a.post(func() {
			if err != nil {
				a.toastErr(err)
				return
			}
			var added, there int
			var first string
			for _, j := range found {
				if a.store.Job(j.ID) != nil {
					there++
					continue
				}
				if a.store.Put(j) == nil {
					if first == "" {
						first = j.ID
					}
					added++
				}
			}
			a.imported(added, there, first, "这个位置没有找到 iBackup 的备份")
		})
	})
}

// imported says what came of an import, and shows the first job that came.
func (a *app) imported(added, there int, first, none string) {
	switch {
	case added > 0:
		a.toast(fmt.Sprintf("导入了 %d 个任务", added))
		a.page = first
		a.refreshAll()
	case there > 0:
		a.toast("这些任务已经在列表里了")
	default:
		a.toast(none)
	}
}
