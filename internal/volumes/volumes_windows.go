//go:build windows

package volumes

import (
	"encoding/binary"
	"fmt"

	"golang.org/x/sys/windows"
)

const (
	ioctlStorageQueryProperty = 0x2D1400 // IOCTL_STORAGE_QUERY_PROPERTY
	busTypeUSB                = 7        // BusTypeUsb, in a disk's descriptor
)

// list reads the drive letters that hold a disk.
func list() ([]Volume, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	var out []Volume
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		letter := string(rune('A'+i)) + ":"
		root, err := windows.UTF16PtrFromString(letter + `\`)
		if err != nil {
			continue
		}
		var kind Kind
		switch windows.GetDriveType(root) {
		case windows.DRIVE_FIXED:
			// Windows takes a hard drive on a USB cable for a fixed drive,
			// as the computer's own: ask what it is plugged into.
			if onUSB(letter) {
				kind = External
			} else {
				kind = Internal
			}
		case windows.DRIVE_REMOVABLE:
			kind = External
		case windows.DRIVE_REMOTE:
			kind = Network
		default:
			continue // a CD-ROM drive, or one with nothing in it
		}
		var free, total, totalFree uint64
		if err := windows.GetDiskFreeSpaceEx(root, &free, &total, &totalFree); err != nil {
			continue
		}
		label, fs := volumeInfo(root)
		if label == "" {
			switch kind {
			case External:
				label = "可移动磁盘"
			case Network:
				label = "网络磁盘"
			default:
				label = "本地磁盘"
			}
		}
		out = append(out, Volume{
			Name: fmt.Sprintf("%s (%s)", label, letter), Path: letter + `\`, FS: fs, Kind: kind,
			Free: int64(free), Total: int64(total),
		})
	}
	Sort(out)
	return out, nil
}

// onUSB tells whether the disk behind a drive letter is plugged into the
// computer by USB. It says false when it cannot tell, as a system that keeps
// its disks to itself does.
func onUSB(letter string) bool {
	// The volume itself, by the name a root path has without its slash,
	// opened to ask what it is, which takes no right over what it holds.
	name, err := windows.UTF16PtrFromString(`\\.\` + letter)
	if err != nil {
		return false
	}
	volume, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(volume)
	// A STORAGE_PROPERTY_QUERY left at zero asks for the device's
	// descriptor, which tells the bus it is on.
	var query [12]byte
	var descriptor [2048]byte
	err = windows.DeviceIoControl(volume, ioctlStorageQueryProperty, &query[0], uint32(len(query)),
		&descriptor[0], uint32(len(descriptor)), nil, nil)
	if err != nil {
		return false
	}
	return busType(descriptor[:]) == busTypeUSB
}

// busType is the bus in a STORAGE_DEVICE_DESCRIPTOR. Its fields are packed
// in the Windows headers and aligned in others', which puts the bus type
// 26 bytes in, or 28: the offsets it gives to the strings after it say
// which, as each is either nothing or a place inside the descriptor.
func busType(d []byte) uint32 {
	size := binary.LittleEndian.Uint32(d[4:])
	if size < 30 || int(size) > len(d) {
		return 0
	}
	for _, at := range []int{26, 28} {
		fits := true
		for _, of := range []int{at - 12, at - 8, at - 4} {
			if v := binary.LittleEndian.Uint32(d[of:]); v != 0 && (v < 30 || v >= size) {
				fits = false
			}
		}
		if fits {
			return binary.LittleEndian.Uint32(d[at:])
		}
	}
	return 0
}

func volumeInfo(root *uint16) (label, fs string) {
	var name, system [261]uint16
	var serial, length, flags uint32
	err := windows.GetVolumeInformation(root, &name[0], uint32(len(name)), &serial, &length, &flags, &system[0], uint32(len(system)))
	if err != nil {
		return "", ""
	}
	return windows.UTF16ToString(name[:]), fsName(windows.UTF16ToString(system[:]))
}

func fsName(fs string) string {
	switch fs {
	case "FAT":
		return "FAT"
	case "FAT32":
		return "FAT32"
	case "exFAT":
		return "ExFAT"
	}
	return fs
}
