package mover

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAreIdentical_SameContent(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	content := []byte("hello photree")
	must(t, os.WriteFile(a, content, 0644))
	must(t, os.WriteFile(b, content, 0644))

	eq, err := AreIdentical(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if !eq {
		t.Error("expected identical")
	}
}

func TestAreIdentical_DifferentSize(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	must(t, os.WriteFile(a, []byte("short"), 0644))
	must(t, os.WriteFile(b, []byte("longer content"), 0644))

	eq, err := AreIdentical(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if eq {
		t.Error("expected not identical (different size)")
	}
}

func TestAreIdentical_SameSizeDifferentContent(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	must(t, os.WriteFile(a, []byte("AAAAA"), 0644))
	must(t, os.WriteFile(b, []byte("BBBBB"), 0644))

	eq, err := AreIdentical(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if eq {
		t.Error("expected not identical (same size, different content)")
	}
}

func TestAreIdentical_MissingFile(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	must(t, os.WriteFile(a, []byte("x"), 0644))
	_, err := AreIdentical(a, filepath.Join(dir, "missing"))
	if err == nil {
		t.Error("expected error for missing file")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
