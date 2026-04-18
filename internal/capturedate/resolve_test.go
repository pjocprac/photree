package capturedate

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pjocprac/photree/internal/scanner"
)

func TestIsValid(t *testing.T) {
	if IsValid(time.Time{}) {
		t.Error("zero time should be invalid")
	}
	if IsValid(time.Date(1969, 12, 31, 23, 59, 59, 0, time.UTC)) {
		t.Error("pre-1970 should be invalid")
	}
	if !IsValid(time.Date(2025, 3, 14, 0, 0, 0, 0, time.Local)) {
		t.Error("2025-03-14 should be valid")
	}
	if IsValid(time.Now().Add(48 * time.Hour)) {
		t.Error("+48h future should be invalid")
	}
	if !IsValid(time.Now().Add(12 * time.Hour)) {
		t.Error("+12h future should be valid (within 24h window)")
	}
}

func TestResolve_MtimeFallback(t *testing.T) {
	// 非サポート拡張子 (.txt) → mtime fallback
	dir := t.TempDir()
	path := filepath.Join(dir, "foo.txt")
	if err := os.WriteFile(path, []byte("hi"), 0644); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2024, 6, 15, 10, 20, 30, 0, time.Local)
	if err := os.Chtimes(path, want, want); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	mf := &scanner.MediaFile{
		SourcePath: path,
		Ext:        ".txt",
		ModTime:    info.ModTime(),
	}
	got := Resolve(mf)
	if got.Source != SourceMtime {
		t.Errorf("source: got %v want SourceMtime", got.Source)
	}
	if !got.Time.Equal(want) {
		t.Errorf("time: got %v want %v", got.Time, want)
	}
}

func TestResolve_UnsupportedExtFallsToMtime(t *testing.T) {
	// 拡張子が .raw など未対応なら即 mtime
	dir := t.TempDir()
	path := filepath.Join(dir, "x.raw")
	if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	mf := &scanner.MediaFile{
		SourcePath: path,
		Ext:        ".raw",
		ModTime:    info.ModTime(),
	}
	got := Resolve(mf)
	if got.Source != SourceMtime {
		t.Errorf("got %v want SourceMtime", got.Source)
	}
}

func TestSourceString(t *testing.T) {
	cases := map[Source]string{
		SourceSubSecDateTimeOriginal: "SubSecDateTimeOriginal",
		SourceDateTimeOriginal:       "DateTimeOriginal",
		SourceQTCreationDate:         "com.apple.quicktime.creationdate",
		SourceMvhd:                   "mvhd",
		SourceCreateDate:             "CreateDate",
		SourceMtime:                  "mtime",
	}
	for s, want := range cases {
		if got := s.String(); got != want {
			t.Errorf("%d: got %q want %q", s, got, want)
		}
	}
}
