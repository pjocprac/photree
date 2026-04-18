package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveAndValidate_Basic(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	mustMkdir(t, src)
	mustMkdir(t, dst)

	resolvedSrc, resolvedDst, err := ResolveAndValidate(src, dst)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resolvedSrc != evalSymlinks(t, src) {
		t.Errorf("resolvedSrc mismatch: got %s want %s", resolvedSrc, src)
	}
	if resolvedDst != evalSymlinks(t, dst) {
		t.Errorf("resolvedDst mismatch: got %s want %s", resolvedDst, dst)
	}
}

func TestResolveAndValidate_RelativePath(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	mustMkdir(t, src)
	mustMkdir(t, dst)

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	resolvedSrc, resolvedDst, err := ResolveAndValidate("src", "dst")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !filepath.IsAbs(resolvedSrc) || !filepath.IsAbs(resolvedDst) {
		t.Errorf("resolved paths should be absolute: src=%s dst=%s", resolvedSrc, resolvedDst)
	}
}

func TestResolveAndValidate_FollowsSymlink(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real-src")
	link := filepath.Join(root, "src-link")
	dst := filepath.Join(root, "dst")
	mustMkdir(t, real)
	mustMkdir(t, dst)
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	resolvedSrc, _, err := ResolveAndValidate(link, dst)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resolvedSrc != evalSymlinks(t, real) {
		t.Errorf("resolvedSrc should follow symlink: got %s want %s", resolvedSrc, real)
	}
}

func TestResolveAndValidate_SamePath(t *testing.T) {
	root := t.TempDir()
	_, _, err := ResolveAndValidate(root, root)
	if err == nil {
		t.Fatal("expected error for source == target")
	}
	if !strings.Contains(err.Error(), "same path") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestResolveAndValidate_SourceInsideTarget(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	mustMkdir(t, src)
	// target = root (root contains src)
	_, _, err := ResolveAndValidate(src, root)
	if err == nil {
		t.Fatal("expected error for source inside target")
	}
	if !strings.Contains(err.Error(), "inside target") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestResolveAndValidate_TargetInsideSourceOK(t *testing.T) {
	// 逆方向は ResolveAndValidate では弾かない (FR-033(d) で scanner 側が除外)
	root := t.TempDir()
	dst := filepath.Join(root, "dst")
	mustMkdir(t, dst)
	_, _, err := ResolveAndValidate(root, dst)
	if err != nil {
		t.Fatalf("target inside source should not be rejected here: %v", err)
	}
}

func TestResolveAndValidate_NonExistent(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "dst")
	mustMkdir(t, dst)
	_, _, err := ResolveAndValidate(filepath.Join(root, "missing"), dst)
	if err == nil {
		t.Fatal("expected error for non-existent source")
	}
}

func TestResolveAndValidate_NotADirectory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file.txt")
	if err := os.WriteFile(file, []byte("hi"), 0644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "dst")
	mustMkdir(t, dst)
	_, _, err := ResolveAndValidate(file, dst)
	if err == nil {
		t.Fatal("expected error for non-directory source")
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0755); err != nil {
		t.Fatal(err)
	}
}

func evalSymlinks(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
