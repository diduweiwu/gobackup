package volumes

import (
	"strings"
	"testing"
)

func TestParseMounts(t *testing.T) {
	// What a desktop reports in /proc/mounts, with a disk on a cable, a USB
	// stick, a network folder and an installation DVD.
	const mounts = `sysfs /sys sysfs rw,nosuid,nodev,noexec,relatime 0 0
proc /proc proc rw,nosuid,nodev,noexec,relatime 0 0
udev /dev devtmpfs rw,nosuid,relatime,size=8083708,nr_inodes=2020927,mode=755,inode64 0 0
tmpfs /run tmpfs rw,nosuid,nodev,noexec,relatime,size=1632960,inode64 0 0
/dev/nvme0n1p2 / ext4 rw,relatime,discard 0 0
cgroup2 /sys/fs/cgroup cgroup2 rw,nosuid,nodev,noexec,relatime,nsdelegate,memory_recursiveprot 0 0
/dev/nvme0n1p1 /boot/efi vfat rw,relatime,fmask=0077,dmask=0077,utf8,errors=remount-ro 0 0
/dev/nvme0n1p3[/@home] /home btrfs rw,relatime,ssd,space_cache=v2,subvolrootid=256 0 0
/dev/nvme0n1p3[/@srv] /srv btrfs rw,relatime,ssd,space_cache=v2,subvolrootid=257 0 0
/dev/sda1 /media/alex/Backup\040Disk exfat rw,nosuid,nodev,relatime,uid=1000,gid=1000,fmask=0022,dmask=0022 0 0
portal /run/user/1000/doc fuse.portal rw,nosuid,nodev,noexec,relatime,user_id=1000,group_id=1000 0 0
gvfsd-fuse /run/user/1000/gvfs fuse.gvfsd-fuse rw,nosuid,nodev,noexec,relatime,user_id=1000,group_id=1000 0 0
nas.local:/export/docs /mnt/docs nfs4 rw,relatime,vers=4.2 0 0
/dev/sdb1 /run/media/alex/U盘 vfat rw,nosuid,nodev,noexec,relatime,uid=1000,gid=1000,fmask=0022,dmask=0022,codepage=936 0 0
/dev/sr0 /media/alex/Ubuntu\04024.04\020amd64 iso9660 ro,nosuid,nodev,noexec,relatime 0 0
/dev/mapper/cryptswap none swap rw 0 0
/dev/sdc2 /media/alex/Unplugged ext4 rw,relatime 0 0
`
	room := func(mount string) (int64, int64, bool) {
		if mount == "/media/alex/Unplugged" {
			return 0, 0, false // unplugged since it was mounted
		}
		return 500, 1000, true
	}
	got := parseMounts(strings.NewReader(mounts), room)
	want := []Volume{
		{Name: "home", Path: "/home", FS: "Btrfs", Kind: Internal, Free: 500, Total: 1000},
		{Name: "系统盘", Path: "/", FS: "EXT4", Kind: Internal, Free: 500, Total: 1000},
		{Name: "Backup Disk", Path: "/media/alex/Backup Disk", FS: "ExFAT", Kind: External, Free: 500, Total: 1000},
		{Name: "U盘", Path: "/run/media/alex/U盘", FS: "FAT32", Kind: External, Free: 500, Total: 1000},
		{Name: "docs", Path: "/mnt/docs", FS: "网络", Kind: Network, Free: 500, Total: 1000},
	}
	for i := range got {
		if i >= len(want) || got[i] != want[i] {
			t.Fatalf("disk %d is %+v, want %+v (all: %+v)", i, got[i], want[min(i, len(want)-1)], got)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("%d disks, want %d: %+v", len(got), len(want), got)
	}
}
