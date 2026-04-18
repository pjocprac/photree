package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Test_US5_VerboseShowsDateSource verifies FR-024: verbose 時に採用された日付ソースが追記される。
func Test_US5_VerboseShowsDateSource(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// JPEG with EXIF DTO → verbose では [DateTimeOriginal]
	jpegPath := filepath.Join(src, "IMG.jpg")
	writeFile(t, jpegPath, buildJPEGWithEXIF(t, "2025:01:15 09:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "-v", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if !strings.Contains(stdout.String(), "[DateTimeOriginal]") {
		t.Errorf("expected [DateTimeOriginal] in verbose output: %q", stdout.String())
	}

	// .txt のような非対応は mtime fallback → [mtime]
	src2 := t.TempDir()
	dst2 := t.TempDir()
	txtPath := filepath.Join(src2, "foo.xyz")
	writeFile(t, txtPath, []byte("hi"))
	mtime := time.Date(2023, 2, 3, 0, 0, 0, 0, time.Local)
	os.Chtimes(txtPath, mtime, mtime)

	stdout.Reset()
	stderr.Reset()
	if exit := run("photree", []string{"-y", "-v", src2, dst2}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if !strings.Contains(stdout.String(), "[mtime]") {
		t.Errorf("expected [mtime] in verbose output: %q", stdout.String())
	}
}

// Test_US5_JobsOneStableOrder verifies FR-025: -j 1 で並列度 1 になり、
// 入力順 (ReadDir 順) に出力が出る。
func Test_US5_JobsOneStableOrder(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// 撮影日を意図的にバラけさせた 5 ファイル
	dates := []string{
		"2025:01:01 12:00:00",
		"2024:06:15 12:00:00",
		"2023:12:31 23:59:59",
		"2025:07:04 10:00:00",
		"2022:03:14 12:00:00",
	}
	for i, d := range dates {
		writeFile(t, filepath.Join(src, "F"+string(rune('A'+i))+".jpg"), buildJPEGWithEXIF(t, d))
	}

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "-j", "1", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	// per-file 行を抽出
	var fileLines []string
	for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
		if strings.Contains(line, " ==> ") && strings.Contains(line, ".jpg") {
			fileLines = append(fileLines, line)
		}
	}
	if len(fileLines) != 5 {
		t.Fatalf("expected 5 file lines, got %d", len(fileLines))
	}
	// -j 1 は逐次実行 → source の ReadDir 順 (アルファベット順) に処理される
	wantOrder := []string{"FA.jpg", "FB.jpg", "FC.jpg", "FD.jpg", "FE.jpg"}
	for i, line := range fileLines {
		if !strings.HasPrefix(line, wantOrder[i]) {
			t.Errorf("line %d: %q does not start with %q", i, line, wantOrder[i])
		}
	}
}

// Test_US5_HelpExits0WithUsage: FR-026
func Test_US5_HelpExits0WithUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "-h"}, nil, &stdout, &stderr); exit != 0 {
		t.Errorf("exit: got %d want 0", exit)
	}
	out := stdout.String()
	for _, want := range []string{"Usage:", "--dry-run", "--verbose", "--jobs", "--recursive", "--help", "Exit codes"} {
		if !strings.Contains(out, want) {
			t.Errorf("usage missing %q: %q", want, out)
		}
	}

	stdout.Reset()
	stderr.Reset()
	if exit := run("photree", []string{"-y", "--help"}, nil, &stdout, &stderr); exit != 0 {
		t.Errorf("--help exit: got %d", exit)
	}
	if !strings.Contains(stdout.String(), "Usage:") {
		t.Errorf("--help output missing Usage")
	}
}

// Test_US5_JobsInvalidExits2 verifies -j 0 が exit 2 で拒否される。
func Test_US5_JobsInvalidExits2(t *testing.T) {
	var stdout, stderr bytes.Buffer
	src := t.TempDir()
	dst := t.TempDir()
	exit := run("photree", []string{"-y", "-j", "0", src, dst}, nil, &stdout, &stderr)
	if exit != 2 {
		t.Errorf("exit: got %d want 2 (stderr=%q)", exit, stderr.String())
	}
}
