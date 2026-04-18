package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test_GroupA_VersionFlag: -V / --version で version 情報を出して exit 0
func Test_GroupA_VersionFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-V"}, nil, &stdout, &stderr); exit != 0 {
		t.Errorf("-V exit: got %d want 0", exit)
	}
	out := stdout.String()
	if !strings.HasPrefix(out, "photree ") {
		t.Errorf("version line should start with 'photree ': %q", out)
	}
	// 位置引数なしでも OK であることを確認
	if stderr.Len() > 0 {
		t.Errorf("stderr should be empty: %q", stderr.String())
	}
}

func Test_GroupA_VersionLongFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"--version"}, nil, &stdout, &stderr); exit != 0 {
		t.Errorf("--version exit: got %d want 0", exit)
	}
	if !strings.Contains(stdout.String(), "photree") {
		t.Errorf("version output: %q", stdout.String())
	}
}

// Test_GroupA_QuietSuppressesPerFileLines
func Test_GroupA_QuietSuppressesPerFileLines(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "A.jpg"), buildJPEGWithEXIF(t, "2025:03:14 12:00:00"))
	writeFile(t, filepath.Join(src, "B.jpg"), buildJPEGWithEXIF(t, "2025:04:01 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "-q", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	out := stdout.String()
	// ヘッダは残る
	if !strings.Contains(out, "Run import") {
		t.Errorf("header should remain: %q", out)
	}
	// サマリは残る
	if !strings.Contains(out, "2 photos/movies imported") {
		t.Errorf("summary should remain: %q", out)
	}
	// per-file 行は出ない (" ==> " を含む行はヘッダのみ)
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.Contains(line, "A.jpg ==>") || strings.Contains(line, "B.jpg ==>") {
			t.Errorf("per-file line should be suppressed: %q", line)
		}
	}
	// ファイルは実際に移動している
	assertFileExists(t, filepath.Join(dst, "2025", "2025-03-14", "A.jpg"))
	assertFileExists(t, filepath.Join(dst, "2025", "2025-04-01", "B.jpg"))
}

// Test_GroupA_CopyPreservesSource: --copy でファイルが複製され source が残る
func Test_GroupA_CopyPreservesSource(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	path := filepath.Join(src, "IMG.jpg")
	writeFile(t, path, buildJPEGWithEXIF(t, "2025:05:10 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "--copy", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	// source 残存
	if _, err := os.Stat(path); err != nil {
		t.Errorf("source should remain in --copy mode: %v", err)
	}
	// target に複製
	assertFileExists(t, filepath.Join(dst, "2025", "2025-05-10", "IMG.jpg"))
	// サマリは "copied"
	if !strings.Contains(stdout.String(), "1 photos/movies copied") {
		t.Errorf("summary should use 'copied': %q", stdout.String())
	}
}

func Test_GroupA_CopyDryRunSummary(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:06:01 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-n", "--copy", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if !strings.Contains(stdout.String(), "would be copied") {
		t.Errorf("dry-run + copy should say 'would be copied': %q", stdout.String())
	}
}

// Test_GroupA_CopyPreservesSourceOnDuplicate: --copy で重複検出時も source は残る
func Test_GroupA_CopyPreservesSourceOnDuplicate(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	content := buildJPEGWithEXIF(t, "2025:07:04 12:00:00")
	srcPath := filepath.Join(src, "IMG.jpg")
	writeFile(t, srcPath, content)

	// 宛先に既に同内容を配置
	existingDir := filepath.Join(dst, "2025", "2025-07-04")
	if err := os.MkdirAll(existingDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(existingDir, "IMG.jpg"), content)

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "--copy", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	// source が残っている (--copy は重複時も source を消さない)
	if _, err := os.Stat(srcPath); err != nil {
		t.Errorf("source should NOT be removed in --copy duplicate: %v", err)
	}
	if !strings.Contains(stdout.String(), "SKIP (duplicate of existing)") {
		t.Errorf("expected SKIP message: %q", stdout.String())
	}
}

// Test_GroupA_GroupByMonth: --group-by month は YYYY/YYYY-MM/ に振り分ける
func Test_GroupA_GroupByMonth(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "A.jpg"), buildJPEGWithEXIF(t, "2025:03:14 12:00:00"))
	writeFile(t, filepath.Join(src, "B.jpg"), buildJPEGWithEXIF(t, "2025:03:28 12:00:00"))
	writeFile(t, filepath.Join(src, "C.jpg"), buildJPEGWithEXIF(t, "2025:04:01 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "--group-by", "month", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	// 月単位フォルダ
	assertFileExists(t, filepath.Join(dst, "2025", "2025-03", "A.jpg"))
	assertFileExists(t, filepath.Join(dst, "2025", "2025-03", "B.jpg"))
	assertFileExists(t, filepath.Join(dst, "2025", "2025-04", "C.jpg"))
	// 日単位フォルダは作られていない
	if _, err := os.Stat(filepath.Join(dst, "2025", "2025-03-14")); err == nil {
		t.Error("day folder should not exist when --group-by month")
	}
}

// Test_GroupA_GroupByYear: --group-by year は YYYY/ に振り分け (日フォルダなし)
func Test_GroupA_GroupByYear(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "A.jpg"), buildJPEGWithEXIF(t, "2025:03:14 12:00:00"))
	writeFile(t, filepath.Join(src, "B.jpg"), buildJPEGWithEXIF(t, "2024:11:30 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "--group-by", "year", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	assertFileExists(t, filepath.Join(dst, "2025", "A.jpg"))
	assertFileExists(t, filepath.Join(dst, "2024", "B.jpg"))
}

// Test_GroupA_GroupByInvalid: 未知の値は exit 2
func Test_GroupA_GroupByInvalid(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "--group-by", "hour", src, dst}, nil, &stdout, &stderr); exit != 2 {
		t.Errorf("exit: got %d want 2", exit)
	}
	if !strings.Contains(stderr.String(), "group-by") {
		t.Errorf("stderr should explain: %q", stderr.String())
	}
}
