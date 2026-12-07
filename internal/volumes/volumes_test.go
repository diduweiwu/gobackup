package volumes

import (
	"os"
	"testing"
)

func TestListHasTheStartupDisk(t *testing.T) {
	v, err := List()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range v {
		t.Logf("%s | %s | %s | %v | free=%d total=%d", x.Name, x.Path, x.FS, x.Kind, x.Free, x.Total)
		if _, err := os.Stat(x.Path); err != nil {
			t.Errorf("%s is listed but cannot be read: %v", x.Path, err)
		}
		if x.Kind == Internal {
			found = true
		}
	}
	if !found {
		t.Errorf("no disk of the computer in %v", v)
	}
}
