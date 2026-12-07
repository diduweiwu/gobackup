// Package scan walks what a job backs up and says what is there, each
// entry before what it holds.
package scan

import (
	"io/fs"
	"os"
	"path/filepath"

	"ibackup/internal/backup/model"
)

// Scan walks the sources and returns what is there. What cannot be read is a
// warning, and left out. visited, when set, hears the count of entries and
// the path of the last one.
func Scan(sources []model.Source, visited func(n int, path string)) (entries []model.Entry, warnings []model.Warning) {
	add := func(e model.Entry, path string) {
		entries = append(entries, e)
		if visited != nil {
			visited(len(entries), path)
		}
	}
	for i, src := range sources {
		src.Path = model.ExpandHome(src.Path)
		info, err := os.Lstat(src.Path)
		if err != nil {
			warnings = append(warnings, model.Warning{Path: src.Path, Message: "读不到这个文件或文件夹"})
			continue
		}
		if !info.IsDir() {
			switch {
			case info.Mode()&fs.ModeSymlink != 0:
				target, err := os.Readlink(src.Path)
				if err != nil {
					warnings = append(warnings, model.Warning{Path: src.Path, Message: "无法读取链接目标"})
					break
				}
				e := folderEntry(i, "", info)
				e.Type, e.Target = model.Symlink, target
				add(e, src.Path)
			case info.Mode().IsRegular():
				e := folderEntry(i, "", info)
				e.Type, e.Size = model.File, info.Size()
				add(e, src.Path)
			default:
				warnings = append(warnings, model.Warning{Path: src.Path, Message: "不是普通的文件,已跳过"})
			}
			continue
		}
		add(model.Entry{Src: i, Type: model.Dir, ModTime: info.ModTime().UnixNano(), Mode: uint32(info.Mode().Perm())}, src.Path)
		filepath.WalkDir(src.Path, func(p string, d fs.DirEntry, err error) error {
			if rel, relErr := filepath.Rel(src.Path, p); relErr != nil || rel == "." {
				return nil // the source itself
			}
			if err != nil {
				warnings = append(warnings, model.Warning{Path: p, Message: "无法访问"})
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			info, err := d.Info()
			if err != nil {
				warnings = append(warnings, model.Warning{Path: p, Message: "无法读取信息"})
				return nil
			}
			rel, _ := filepath.Rel(src.Path, p)
			e := folderEntry(i, filepath.ToSlash(rel), info)
			switch {
			case d.Type()&fs.ModeSymlink != 0:
				target, err := os.Readlink(p)
				if err != nil {
					warnings = append(warnings, model.Warning{Path: p, Message: "无法读取链接目标"})
					return nil
				}
				e.Type, e.Target = model.Symlink, target
			case d.IsDir():
			case d.Type().IsRegular():
				e.Type, e.Size = model.File, info.Size()
			default:
				warnings = append(warnings, model.Warning{Path: p, Message: "不是普通的文件,已跳过"})
				return nil
			}
			add(e, p)
			return nil
		})
	}
	return entries, warnings
}

// folderEntry describes info at rel below source i, as a folder: the caller
// makes it a file or a link.
func folderEntry(i int, rel string, info os.FileInfo) model.Entry {
	return model.Entry{Src: i, Rel: rel, Type: model.Dir, ModTime: info.ModTime().UnixNano(), Mode: uint32(info.Mode().Perm())}
}
