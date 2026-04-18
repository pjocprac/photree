package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test_US6_RecursiveMovesNestedFiles verifies -r walks subdirectories.
func Test_US6_RecursiveMovesNestedFiles(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	must2(t, os.MkdirAll(filepath.Join(src, "sub1"), 0755))
	must2(t, os.MkdirAll(filepath.Join(src, "sub2", "sub3"), 0755))
	writeFile(t, filepath.Join(src, "sub1", "IMG_A.jpg"), buildJPEGWithEXIF(t, "2025:05:10 12:00:00"))
	writeFile(t, filepath.Join(src, "sub2", "sub3", "IMG_B.jpg"), buildJPEGWithEXIF(t, "2025:06:01 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "-r", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	assertFileExists(t, filepath.Join(dst, "2025", "2025-05-10", "IMG_A.jpg"))
	assertFileExists(t, filepath.Join(dst, "2025", "2025-06-01", "IMG_B.jpg"))
}

// Test_US6_NonRecursiveLeavesNestedUntouched: -r なしではサブディレクトリは不変。
func Test_US6_NonRecursiveLeavesNestedUntouched(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	must2(t, os.MkdirAll(filepath.Join(src, "sub"), 0755))
	writeFile(t, filepath.Join(src, "sub", "nested.jpg"), buildJPEGWithEXIF(t, "2025:01:01 12:00:00"))
	writeFile(t, filepath.Join(src, "top.jpg"), buildJPEGWithEXIF(t, "2025:02:02 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	// top.jpg だけが動いた
	assertFileExists(t, filepath.Join(dst, "2025", "2025-02-02", "top.jpg"))
	// nested.jpg は source 側にそのまま残る
	if _, err := os.Stat(filepath.Join(src, "sub", "nested.jpg")); err != nil {
		t.Errorf("nested file should remain: %v", err)
	}
	// dst に 2025-01-01 フォルダが無いことも確認
	if _, err := os.Stat(filepath.Join(dst, "2025", "2025-01-01")); err == nil {
		t.Error("target should not contain nested date folder")
	}
}

// Test_US6_PhotoslibrarySkipped verifies macOS パッケージが走査対象外になること。
func Test_US6_PhotoslibrarySkipped(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	libDir := filepath.Join(src, "Photos.photoslibrary", "originals")
	must2(t, os.MkdirAll(libDir, 0755))
	writeFile(t, filepath.Join(libDir, "protected.jpg"), buildJPEGWithEXIF(t, "2025:03:14 12:00:00"))
	writeFile(t, filepath.Join(src, "free.jpg"), buildJPEGWithEXIF(t, "2025:04:04 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "-r", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	assertFileExists(t, filepath.Join(dst, "2025", "2025-04-04", "free.jpg"))
	// ライブラリ内のファイルは動いていない
	if _, err := os.Stat(filepath.Join(libDir, "protected.jpg")); err != nil {
		t.Error("photoslibrary file should remain untouched")
	}
	// protected.jpg が dst にも現れていない
	if _, err := os.Stat(filepath.Join(dst, "2025", "2025-03-14", "protected.jpg")); err == nil {
		t.Error("photoslibrary file should not have been imported")
	}
}

// Test_US6_TargetInsideSourceCycleAvoided: source ⊇ target のとき target サブツリーを走査しない。
func Test_US6_TargetInsideSourceCycleAvoided(t *testing.T) {
	root := t.TempDir()
	src := root
	dst := filepath.Join(root, "archive")
	must2(t, os.MkdirAll(filepath.Join(dst, "2024", "2024-01-01"), 0755))
	// 既に振り分け済みの fake ファイル
	writeFile(t, filepath.Join(dst, "2024", "2024-01-01", "already.jpg"), buildJPEGWithEXIF(t, "2024:01:01 12:00:00"))
	// source に新ファイル
	writeFile(t, filepath.Join(src, "new.jpg"), buildJPEGWithEXIF(t, "2025:05:05 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "-r", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	// new.jpg は移動、already.jpg は不変 (再取り込みされていない)
	assertFileExists(t, filepath.Join(dst, "2025", "2025-05-05", "new.jpg"))
	assertFileExists(t, filepath.Join(dst, "2024", "2024-01-01", "already.jpg"))

	// 出力に already.jpg が現れていないこと (走査対象外)
	if strings.Contains(stdout.String(), "already.jpg") {
		t.Errorf("already-sorted file should not appear in output: %q", stdout.String())
	}
}

// Test_US6_EmptySubDirsNotPruned: 再帰実行後、空になったサブディレクトリは残る (v1 スコープ)。
func Test_US6_EmptySubDirsNotPruned(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	sub := filepath.Join(src, "day1")
	must2(t, os.MkdirAll(sub, 0755))
	writeFile(t, filepath.Join(sub, "only.jpg"), buildJPEGWithEXIF(t, "2025:07:01 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "-r", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d", exit)
	}

	// ファイルは移動
	assertFileExists(t, filepath.Join(dst, "2025", "2025-07-01", "only.jpg"))
	// サブディレクトリは空でも残る
	if info, err := os.Stat(sub); err != nil || !info.IsDir() {
		t.Errorf("empty subdirectory should remain: %v", err)
	}
}

func must2(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
