package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Test_LivePhoto_MOVFollowsPairedImage: 同ステムの HEIC と MOV が一緒に動く。
func Test_LivePhoto_MOVFollowsPairedImage(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// ペア画像: EXIF DTO = 2025-03-14
	heicPath := filepath.Join(src, "IMG_1234.HEIC")
	writeFile(t, heicPath, buildHEIFWithEXIF(t, "2025:03:14 12:00:00"))

	// Live Photo の MOV: 撮影日無し (仮の空データ)。
	// mtime は別の日付 (2020-01-01) にしておき、借用が効いていれば
	// 2025-03-14 に振り分けられる。
	movPath := filepath.Join(src, "IMG_1234.MOV")
	writeFile(t, movPath, []byte("not a real mov"))
	oldTime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)
	if err := os.Chtimes(movPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	// 両方とも 2025/2025-03-14/ に入る
	assertFileExists(t, filepath.Join(dst, "2025", "2025-03-14", "IMG_1234.HEIC"))
	assertFileExists(t, filepath.Join(dst, "2025", "2025-03-14", "IMG_1234.MOV"))
	// mtime 由来の 2020/2020-01-01/ には入っていない
	if _, err := os.Stat(filepath.Join(dst, "2020", "2020-01-01", "IMG_1234.MOV")); err == nil {
		t.Error("MOV should not land in mtime-based folder when paired as Live Photo")
	}
}

// Test_LivePhoto_StandaloneMOVStillSortedByMetadata:
// ペア画像がない単独 MOV は従来通り QuickTime / mtime で解決される。
func Test_LivePhoto_StandaloneMOVStillSortedByMetadata(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// mtime で 2024-06-15 に振り分けたい単独 MOV (中身は QT ではない合成バイト列なので
	// 最終フォールバックの mtime が使われる)
	movPath := filepath.Join(src, "standalone.mov")
	writeFile(t, movPath, []byte("not a mov"))
	mtime := time.Date(2024, 6, 15, 10, 0, 0, 0, time.Local)
	if err := os.Chtimes(movPath, mtime, mtime); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	// 単独 MOV は自身の日付 (mtime) で振り分け
	assertFileExists(t, filepath.Join(dst, "2024", "2024-06-15", "standalone.mov"))
}

// Test_LivePhoto_WithAAETriplet: Live Photo 画像 + MOV + AAE の 3 ファイルが
// すべて同じ日付フォルダに入ることを確認 (AAE も MOV も画像に追従)。
func Test_LivePhoto_WithAAETriplet(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	writeFile(t, filepath.Join(src, "IMG_7777.HEIC"), buildHEIFWithEXIF(t, "2025:08:15 14:00:00"))
	writeFile(t, filepath.Join(src, "IMG_7777.MOV"), []byte("mov"))
	writeFile(t, filepath.Join(src, "IMG_7777.AAE"), []byte("<aae/>"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	dir := filepath.Join(dst, "2025", "2025-08-15")
	assertFileExists(t, filepath.Join(dir, "IMG_7777.HEIC"))
	assertFileExists(t, filepath.Join(dir, "IMG_7777.MOV"))
	assertFileExists(t, filepath.Join(dir, "IMG_7777.AAE"))
}
