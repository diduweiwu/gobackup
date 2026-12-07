//go:build linux

package volumes

import (
	"os"
	"syscall"
)

// list reads /proc/mounts.
func list() ([]Volume, error) {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseMounts(f, func(mount string) (int64, int64, bool) {
		var st syscall.Statfs_t
		if err := syscall.Statfs(mount, &st); err != nil {
			return 0, 0, false
		}
		return int64(st.Bavail) * int64(st.Bsize), int64(st.Blocks) * int64(st.Bsize), true
	}), nil
}
