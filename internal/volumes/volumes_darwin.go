//go:build darwin

package volumes

import (
	"os"
	"path/filepath"
	"syscall"
)

// list reads /Volumes, where macOS mounts every disk. The disk it started
// from is a link there to /, so it is listed once.
func list() ([]Volume, error) {
	entries, err := os.ReadDir("/Volumes")
	if err != nil {
		return nil, err
	}
	var out []Volume
	boot := false
	for _, e := range entries {
		path := filepath.Join("/Volumes", e.Name())
		if e.Type()&os.ModeSymlink != 0 {
			if real, err := filepath.EvalSymlinks(path); err == nil && real == "/" {
				boot = true
				path = "/"
			} else {
				continue // a link to a disk listed elsewhere
			}
		}
		if v, ok := describe(path, e.Name()); ok {
			out = append(out, v)
		}
	}
	if !boot {
		if v, ok := describe("/", "Macintosh HD"); ok {
			out = append(out, v)
		}
	}
	Sort(out)
	return out, nil
}

func describe(path, name string) (Volume, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return Volume{}, false
	}
	fs := cstr(&st.Fstypename)
	return Volume{
		Name: name, Path: path, FS: fsName(fs), Kind: kindOf(fs, path),
		Free: int64(st.Bavail) * int64(st.Bsize), Total: int64(st.Blocks) * int64(st.Bsize),
	}, true
}

func cstr(b *[16]int8) string {
	s := make([]byte, 0, len(b))
	for _, c := range b {
		if c == 0 {
			break
		}
		s = append(s, byte(c))
	}
	return string(s)
}

// networkFS are the file systems macOS mounts from other computers.
var networkFS = map[string]bool{"smbfs": true, "afpfs": true, "nfs": true, "webdav": true, "cifs": true}

func kindOf(fs, path string) Kind {
	switch {
	case path == "/":
		return Internal
	case networkFS[fs]:
		return Network
	}
	return External
}

func fsName(fs string) string {
	switch fs {
	case "apfs":
		return "APFS"
	case "hfs":
		return "HFS+"
	case "exfat":
		return "ExFAT"
	case "msdos":
		return "FAT32"
	case "ntfs", "ntfs3", "fuseblk":
		return "NTFS"
	case "smbfs", "afpfs", "nfs", "webdav":
		return "网络"
	case "fusefs":
		return "FUSE"
	}
	return fs
}
