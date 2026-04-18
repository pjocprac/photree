package scanner

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestScanFlat_Basic(t *testing.T) {
	src := t.TempDir()
	must(t, os.WriteFile(filepath.Join(src, "a.jpg"), []byte("j"), 0644))
	must(t, os.WriteFile(filepath.Join(src, "b.HEIC"), []byte("h"), 0644))
	must(t, os.WriteFile(filepath.Join(src, "c.AAE"), []byte("a"), 0644))

	files, err := ScanFlat(src)
	if err != nil {
		t.Fatalf("ScanFlat: %v", err)
	}
	names := namesOf(files)
	sort.Strings(names)
	want := []string{"a.jpg", "b.HEIC", "c.AAE"}
	sort.Strings(want)
	if !equalStrings(names, want) {
		t.Errorf("names: got %v want %v", names, want)
	}
}

func TestScanFlat_SkipsHiddenFiles(t *testing.T) {
	src := t.TempDir()
	must(t, os.WriteFile(filepath.Join(src, "visible.jpg"), []byte("v"), 0644))
	must(t, os.WriteFile(filepath.Join(src, ".hidden"), []byte("h"), 0644))
	must(t, os.WriteFile(filepath.Join(src, ".DS_Store"), []byte("x"), 0644))

	files, err := ScanFlat(src)
	if err != nil {
		t.Fatalf("ScanFlat: %v", err)
	}
	if got := len(files); got != 1 {
		t.Fatalf("expected 1 file, got %d (%v)", got, namesOf(files))
	}
	if files[0].Name() != "visible.jpg" {
		t.Errorf("got %q", files[0].Name())
	}
}

func TestScanFlat_IgnoresSubdirectoriesByDefault(t *testing.T) {
	src := t.TempDir()
	sub := filepath.Join(src, "sub")
	must(t, os.MkdirAll(sub, 0755))
	must(t, os.WriteFile(filepath.Join(src, "top.jpg"), []byte("t"), 0644))
	must(t, os.WriteFile(filepath.Join(sub, "nested.jpg"), []byte("n"), 0644))

	files, err := ScanFlat(src)
	if err != nil {
		t.Fatalf("ScanFlat: %v", err)
	}
	if got := len(files); got != 1 {
		t.Fatalf("expected 1 file (top.jpg only), got %d (%v)", got, namesOf(files))
	}
	if files[0].Name() != "top.jpg" {
		t.Errorf("got %q", files[0].Name())
	}
}

func TestScanFlat_SkipsSymlinks(t *testing.T) {
	src := t.TempDir()
	target := filepath.Join(src, "real.jpg")
	must(t, os.WriteFile(target, []byte("r"), 0644))

	link := filepath.Join(src, "link.jpg")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	files, err := ScanFlat(src)
	if err != nil {
		t.Fatalf("ScanFlat: %v", err)
	}
	names := namesOf(files)
	sort.Strings(names)
	// link.jpg は symlink なのでスキップ、real.jpg 1つだけ残る
	if len(names) != 1 || names[0] != "real.jpg" {
		t.Errorf("got %v want [real.jpg]", names)
	}
}

func TestScanFlat_ExtLowercased(t *testing.T) {
	src := t.TempDir()
	must(t, os.WriteFile(filepath.Join(src, "A.JPG"), []byte("x"), 0644))
	must(t, os.WriteFile(filepath.Join(src, "B.Heic"), []byte("x"), 0644))

	files, err := ScanFlat(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		switch f.Name() {
		case "A.JPG":
			if f.Ext != ".jpg" {
				t.Errorf("A.JPG ext: got %q want .jpg", f.Ext)
			}
		case "B.Heic":
			if f.Ext != ".heic" {
				t.Errorf("B.Heic ext: got %q want .heic", f.Ext)
			}
		}
	}
}

func TestScanFlat_AAEFlagged(t *testing.T) {
	src := t.TempDir()
	must(t, os.WriteFile(filepath.Join(src, "IMG_1234.AAE"), []byte("a"), 0644))
	must(t, os.WriteFile(filepath.Join(src, "IMG_1234.heic"), []byte("h"), 0644))

	files, err := ScanFlat(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Name() == "IMG_1234.AAE" && !f.IsAAE {
			t.Error("AAE flag not set")
		}
		if f.Name() == "IMG_1234.heic" && f.IsAAE {
			t.Error("non-AAE marked as AAE")
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func namesOf(fs []*MediaFile) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Name()
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
