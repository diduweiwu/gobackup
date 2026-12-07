//go:build windows

package volumes

import (
	"encoding/binary"
	"testing"
)

// descriptor is a disk's descriptor with its strings at the offsets given:
// busType at, then the offsets before it, four bytes each, nearest first.
func descriptor(bus uint32, at int, offsets ...int) []byte {
	d := make([]byte, 96)
	binary.LittleEndian.PutUint32(d[4:], uint32(len(d)))
	for k, of := range offsets {
		binary.LittleEndian.PutUint32(d[at-4*(k+1):], uint32(of))
	}
	binary.LittleEndian.PutUint32(d[at:], bus)
	return d
}

func TestBusTypeOfADescriptor(t *testing.T) {
	// The Windows headers disagree on how the descriptor is laid out: the
	// bus type is 26 bytes in, or 28, with three offsets before it, or four.
	for _, c := range []struct {
		name string
		d    []byte
		bus  uint32
	}{
		{"packed", descriptor(busTypeUSB, 26, 36, 44, 52), busTypeUSB},
		{"aligned", descriptor(busTypeUSB, 28, 36, 40, 48), busTypeUSB},
		{"four offsets", descriptor(busTypeUSB, 28, 32, 36, 40, 44), busTypeUSB},
		{"inside the computer", descriptor(11, 26, 36, 44, 52), 11},
		{"without strings", descriptor(busTypeUSB, 26, 0, 0, 0), busTypeUSB},
		{"not a descriptor", make([]byte, 96), 0},
	} {
		if bus := busType(c.d); bus != c.bus {
			t.Errorf("%s: bus type %d, want %d", c.name, bus, c.bus)
		}
	}
}
