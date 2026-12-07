package scan

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"ibackup/internal/backup/model"
)

func TestScanListsWhatIsThere(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "Projects")
	put := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(folder, "a.txt"), "alpha")
	put(filepath.Join(folder, "sub", "b.txt"), "beta")
	if err := os.Mkdir(filepath.Join(folder, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	links := 0
	if runtime.GOOS != "windows" {
		if err := os.Symlink("a.txt", filepath.Join(folder, "link")); err != nil {
			t.Fatal(err)
		}
		links = 1
	}
	notes := filepath.Join(root, "notes.txt")
	put(notes, "alpha")
	gone := filepath.Join(root, "gone.txt")

	entries, warnings := Scan([]model.Source{{Path: folder}, {Path: notes}, {Path: gone}}, nil)

	// A folder comes before what it holds, and what it holds comes before
	// what is deeper still.
	var got []string
	for _, e := range entries {
		got = append(got, string(e.Type)+":"+e.Rel)
	}
	want := []string{"d:", "f:a.txt", "d:empty", "d:sub", "f:sub/b.txt"}
	if links == 1 {
		// WalkDir goes by name, so the link comes before "sub".
		want = []string{"d:", "f:a.txt", "d:empty", "l:link", "d:sub", "f:sub/b.txt"}
	}
	want = append(want, "f:") // the file on its own
	if len(got) != len(want) {
		t.Fatalf("scan found %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d is %s, want %s", i, got[i], want[i])
		}
	}
	// Each entry knows its source and its size.
	last := entries[len(entries)-1]
	if last.Src != 1 || last.Size != 5 || entries[1].Size != 5 || entries[1].Src != 0 {
		t.Errorf("sources and sizes: %+v %+v", entries[1], last)
	}
	if entries[0].ModTime == 0 || entries[0].Mode == 0 {
		t.Errorf("a folder records its time and mode: %+v", entries[0])
	}
	for _, e := range entries {
		if e.Type == model.Symlink && e.Target != "a.txt" {
			t.Errorf("the link points at %q, want a.txt", e.Target)
		}
	}
	// What is not there is a warning, and no entry.
	if len(warnings) != 1 || warnings[0].Path != gone {
		t.Errorf("warnings %+v, want one for %s", warnings, gone)
	}
}

func TestStatAndMeasure(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "Projects")
	if err := os.MkdirAll(filepath.Join(folder, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(folder, "a.txt"):    "alpha",
		filepath.Join(folder, "sub", "b"): "be",
		filepath.Join(root, "notes.txt"):  "note",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if Stat(folder) != SourceFolder || Stat(filepath.Join(root, "notes.txt")) != SourceFile || Stat(filepath.Join(root, "no")) != SourceMissing {
		t.Errorf("Stat says %d, %d, %d; want a folder, a file, missing", Stat(folder), Stat(filepath.Join(root, "notes.txt")), Stat(filepath.Join(root, "no")))
	}
	if files, size := Measure(folder); files != 2 || size != 7 {
		t.Errorf("a folder holds %d files of %d bytes, want 2 and 7", files, size)
	}
	if files, size := Measure(filepath.Join(root, "notes.txt")); files != 1 || size != 4 {
		t.Errorf("a file is %d files of %d bytes, want 1 and 4", files, size)
	}
	if files, size := Measure(filepath.Join(root, "no")); files != 0 || size != 0 {
		t.Errorf("what is not there is %d files of %d bytes, want nothing", files, size)
	}
}
