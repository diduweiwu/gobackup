// Package volumes lists the disks a user can back up to, with the room
// they have left.
package volumes

import "sort"

// Kind tells a disk of the computer from one plugged into it, and from one
// on the network.
type Kind int

// The kinds of disks.
const (
	Internal Kind = iota
	External
	Network
)

func (k Kind) String() string {
	switch k {
	case External:
		return "外置磁盘"
	case Network:
		return "网络磁盘"
	}
	return "本机磁盘"
}

// Volume is a disk, or a partition of one, by its root path.
type Volume struct {
	Name string
	Path string
	// FS is the file system as people name it: "APFS", "ExFAT", "NTFS"…
	FS    string
	Kind  Kind
	Free  int64
	Total int64
}

// List returns the disks mounted on the computer.
func List() ([]Volume, error) { return list() }

// Sort puts the computer's disks first, then the rest by name.
func Sort(v []Volume) {
	sort.Slice(v, func(i, j int) bool {
		if v[i].Kind != v[j].Kind {
			return v[i].Kind < v[j].Kind
		}
		return v[i].Name < v[j].Name
	})
}
