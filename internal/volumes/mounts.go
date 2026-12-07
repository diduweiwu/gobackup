package volumes

import (
	"bufio"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

// On Linux the disks are what the system reports mounted, as /proc/mounts
// tells. parseMounts lists them: the room on each is asked of room.

// pseudo are the file systems Linux mounts that are not disks.
var pseudo = map[string]bool{
	"proc": true, "sysfs": true, "tmpfs": true, "devtmpfs": true, "devpts": true, "devfs": true,
	"cgroup": true, "cgroup2": true, "securityfs": true, "pstore": true, "debugfs": true,
	"tracefs": true, "configfs": true, "fusectl": true, "mqueue": true, "hugetlbfs": true,
	"rpc_pipefs": true, "binfmt_misc": true, "autofs": true, "nsfs": true, "ramfs": true,
	"efivarfs": true, "bpf": true, "overlay": true, "squashfs": true, "portal": true,
	"fuse.portal": true, "fuse.gvfsd-fuse": true, "selinuxfs": true, "systemd-1": true,
	"iso9660": true, "usbfs": true, "swap": true,
}

// network are the file systems mounted from other computers.
var network = map[string]bool{
	"nfs": true, "nfs4": true, "cifs": true, "smbfs": true, "9p": true, "fuse.sshfs": true,
	"sshfs": true, "glusterfs": true, "ceph": true, "fuse.rclone": true,
}

// parseMounts lists the disks in the lines of /proc/mounts. room gives the
// bytes free and the bytes there are on a mount point, or false for one it
// cannot read.
func parseMounts(r io.Reader, room func(mount string) (free, total int64, ok bool)) []Volume {
	var out []Volume
	// A disk mounted in more than one place, as a btrfs system's folders
	// are, is listed once.
	seen := map[string]bool{}
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64*1024), 1<<20)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) < 3 {
			continue
		}
		mount, fs := unescape(fields[1]), fields[2]
		if mount == "none" || pseudo[fs] || systemPath(mount) {
			continue
		}
		disk := fields[0]
		if at := strings.Index(disk, "["); at >= 0 { // /dev/sda2[/@home] is /dev/sda2
			disk = disk[:at]
		}
		if seen[disk] {
			continue
		}
		seen[disk] = true
		free, total, ok := room(mount)
		if !ok {
			continue
		}
		name := filepath.Base(mount)
		if mount == "/" {
			name = "系统盘"
		}
		out = append(out, Volume{
			Name: name, Path: mount, FS: mountFS(fs), Kind: mountKind(fs, mount), Free: free, Total: total,
		})
	}
	Sort(out)
	return out
}

// systemPath tells whether the system mounts one of its own folders there,
// not a disk a user would keep files on. /run/media is where a desktop
// mounts what is plugged in: it stays.
func systemPath(mount string) bool {
	for _, p := range []string{"/proc", "/sys", "/dev", "/run/user", "/snap", "/boot", "/var/lib/docker", "/var/lib/containers"} {
		if mount == p || strings.HasPrefix(mount, p+"/") {
			return true
		}
	}
	return false
}

// unescape gives back the spaces and the like that /proc/mounts writes in octal.
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// mountKind tells a disk plugged into the computer from the computer's own:
// a desktop mounts the former under /media or /run/media.
func mountKind(fs, mount string) Kind {
	if network[fs] {
		return Network
	}
	for _, p := range []string{"/media", "/mnt", "/run/media", "/Volumes"} {
		if strings.HasPrefix(mount, p+"/") {
			return External
		}
	}
	return Internal
}

// mountFS names a Linux file system as people do.
func mountFS(fs string) string {
	switch fs {
	case "ext2", "ext3", "ext4":
		return strings.ToUpper(fs)
	case "vfat", "msdos":
		return "FAT32"
	case "exfat":
		return "ExFAT"
	case "ntfs", "ntfs3", "fuseblk":
		return "NTFS"
	case "btrfs":
		return "Btrfs"
	case "xfs":
		return "XFS"
	case "zfs":
		return "ZFS"
	case "f2fs":
		return "F2FS"
	case "hfsplus":
		return "HFS+"
	case "apfs":
		return "APFS"
	case "fuse.sshfs", "sshfs":
		return "SSHFS"
	case "cifs", "smbfs", "nfs", "nfs4":
		return "网络"
	}
	return fs
}
