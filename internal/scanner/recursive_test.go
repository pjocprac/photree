package scanner

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestScanRecursive_WalksAllDepths(t *testing.T) {
	src := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(src, "sub1", "deep"), 0755))
	must(t, os.MkdirAll(filepath.Join(src, "sub2"), 0755))
	must(t, os.WriteFile(filepath.Join(src, "top.jpg"), []byte("t"), 0644))
	must(t, os.WriteFile(filepath.Join(src, "sub1", "a.jpg"), []byte("a"), 0644))
	must(t, os.WriteFile(filepath.Join(src, "sub1", "deep", "b.jpg"), []byte("b"), 0644))
	must(t, os.WriteFile(filepath.Join(src, "sub2", "c.jpg"), []byte("c"), 0644))

	files, err := ScanRecursive(src, "")
	if err != nil {
		t.Fatal(err)
	}
	names := relPathsOf(files)
	sort.Strings(names)
	want := []string{
		"sub1/a.jpg",
		"sub1/deep/b.jpg",
		"sub2/c.jpg",
		"top.jpg",
	}
	sort.Strings(want)
	if !equalStrings(names, want) {
		t.Errorf("got %v want %v", names, want)
	}
}

func TestScanRecursive_SkipsDotDirs(t *testing.T) {
	src := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(src, ".git", "objects"), 0755))
	must(t, os.WriteFile(filepath.Join(src, "visible.jpg"), []byte("v"), 0644))
	must(t, os.WriteFile(filepath.Join(src, ".git", "objects", "hidden"), []byte("x"), 0644))

	files, err := ScanRecursive(src, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name() != "visible.jpg" {
		t.Errorf("got %v", namesOf(files))
	}
}

func TestScanRecursive_SkipsPackageDirs(t *testing.T) {
	src := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(src, "Photos.photoslibrary", "data"), 0755))
	must(t, os.MkdirAll(filepath.Join(src, "My.app", "Contents"), 0755))
	must(t, os.WriteFile(filepath.Join(src, "normal.jpg"), []byte("n"), 0644))
	must(t, os.WriteFile(filepath.Join(src, "Photos.photoslibrary", "data", "inside.jpg"), []byte("i"), 0644))
	must(t, os.WriteFile(filepath.Join(src, "My.app", "Contents", "bin"), []byte("b"), 0644))

	files, err := ScanRecursive(src, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name() != "normal.jpg" {
		t.Errorf("package dir not skipped: %v", namesOf(files))
	}
}

func TestScanRecursive_SkipsSymlinkDirs(t *testing.T) {
	src := t.TempDir()
	real := filepath.Join(src, "real")
	must(t, os.MkdirAll(real, 0755))
	must(t, os.WriteFile(filepath.Join(real, "inside.jpg"), []byte("i"), 0644))

	link := filepath.Join(src, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	must(t, os.WriteFile(filepath.Join(src, "top.jpg"), []byte("t"), 0644))

	files, err := ScanRecursive(src, "")
	if err != nil {
		t.Fatal(err)
	}
	// real/inside.jpg と top.jpg は取れるが、link/inside.jpg は取れない (symlink dir を辿らない)
	got := relPathsOf(files)
	sort.Strings(got)
	want := []string{"real/inside.jpg", "top.jpg"}
	if !equalStrings(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestScanRecursive_SkipsTargetSubtreeInsideSource(t *testing.T) {
	src := t.TempDir()
	dst := filepath.Join(src, "archive")
	must(t, os.MkdirAll(filepath.Join(dst, "2024", "2024-01-01"), 0755))
	must(t, os.WriteFile(filepath.Join(dst, "2024", "2024-01-01", "already.jpg"), []byte("a"), 0644))
	must(t, os.WriteFile(filepath.Join(src, "new.jpg"), []byte("n"), 0644))

	files, err := ScanRecursive(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	// target 配下は走査対象外
	names := namesOf(files)
	if len(names) != 1 || names[0] != "new.jpg" {
		t.Errorf("target subtree not skipped: %v", names)
	}
}

func TestIsPackageDir(t *testing.T) {
	cases := map[string]bool{
		"Photos.photoslibrary": true,
		"MY.APP":               true, // case-insensitive
		"My.bundle":            true,
		"sub.framework":        true,
		"foo.aplibrary":        true,
		"thing.pkg":            true,
		"regular":              false,
		"photos":               false,
		"photoslibrary":        false, // ドット無し
	}
	for name, want := range cases {
		if got := IsPackageDir(name); got != want {
			t.Errorf("IsPackageDir(%q): got %v want %v", name, got, want)
		}
	}
}

func relPathsOf(fs []*MediaFile) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = filepath.ToSlash(f.RelativePath)
	}
	return out
}
