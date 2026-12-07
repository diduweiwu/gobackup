package backup

import (
	"testing"
)

func TestFormatSizeAndCount(t *testing.T) {
	for in, want := range map[int64]string{0: "0 B", 951: "951 B", 1024: "1.0 KB", 1536: "1.5 KB", 12 * 1 << 20: "12 MB", 1 << 30: "1.0 GB"} {
		if got := FormatSize(in); got != want {
			t.Errorf("FormatSize(%d) = %s, want %s", in, got, want)
		}
	}
	for in, want := range map[int64]string{0: "0", 999: "999", 1204: "1,204", 1234567: "1,234,567"} {
		if got := FormatCount(in); got != want {
			t.Errorf("FormatCount(%d) = %s, want %s", in, got, want)
		}
	}
}
