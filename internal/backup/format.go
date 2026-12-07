package backup

import "fmt"

// Units of bytes, in powers of 1024, as desktops show sizes.
var sizeUnits = []string{"B", "KB", "MB", "GB", "TB", "PB"}

// FormatSize writes a number of bytes as "834 B", "1.5 MB" or "12 GB".
func FormatSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	unit := 0
	for value >= 1024 && unit < len(sizeUnits)-1 {
		value /= 1024
		unit++
	}
	if value < 10 {
		return fmt.Sprintf("%.1f %s", value, sizeUnits[unit])
	}
	return fmt.Sprintf("%.0f %s", value, sizeUnits[unit])
}

// FormatCount writes a number with commas every three digits: "1,204".
func FormatCount(n int64) string {
	s := fmt.Sprint(n)
	negative := s[0] == '-'
	if negative {
		s = s[1:]
	}
	var b []byte
	for i, d := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			b = append(b, ',')
		}
		b = append(b, d)
	}
	if negative {
		return "-" + string(b)
	}
	return string(b)
}
