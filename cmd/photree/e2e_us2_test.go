package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Test_US2_AAEFollowsPairImage は .AAE がペア画像と同じ日付フォルダに入ることを検証する。
func Test_US2_AAEFollowsPairImage(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// ペア画像: EXIF DateTimeOriginal = 2025-03-14
	imgPath := filepath.Join(src, "IMG_1234.jpg")
	writeFile(t, imgPath, buildJPEGWithEXIF(t, "2025:03:14 12:00:00"))

	// ペア AAE: 中身は任意、mtime は別の日 (2020-01-01) — 撮影日は借用されるはず
	aaePath := filepath.Join(src, "IMG_1234.AAE")
	writeFile(t, aaePath, []byte("<aae/>"))
	oldTime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)
	if err := os.Chtimes(aaePath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	// 両方が 2025/2025-03-14/ に入っている (AAE は Pair の撮影日を借用)
	assertFileExists(t, filepath.Join(dst, "2025", "2025-03-14", "IMG_1234.jpg"))
	assertFileExists(t, filepath.Join(dst, "2025", "2025-03-14", "IMG_1234.AAE"))
	// AAE が mtime ベースの 2020/2020-01-01/ に入っていないこと
	if _, err := os.Stat(filepath.Join(dst, "2020", "2020-01-01", "IMG_1234.AAE")); err == nil {
		t.Error("AAE should not land in mtime-based folder when paired")
	}
}

func Test_US2_OrphanAAEFallsToMtime(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	aaePath := filepath.Join(src, "IMG_9999.AAE")
	writeFile(t, aaePath, []byte("<aae/>"))
	mtime := time.Date(2023, 8, 20, 10, 0, 0, 0, time.Local)
	if err := os.Chtimes(aaePath, mtime, mtime); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	assertFileExists(t, filepath.Join(dst, "2023", "2023-08-20", "IMG_9999.AAE"))
}

func Test_US2_CaseInsensitiveStem(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// stem の大文字小文字が違う (HEIC と aae)
	imgPath := filepath.Join(src, "IMG_5555.HEIC")
	writeFile(t, imgPath, buildHEIFWithEXIF(t, "2024:11:30 15:00:00"))
	aaePath := filepath.Join(src, "img_5555.aae")
	writeFile(t, aaePath, []byte("<aae/>"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	assertFileExists(t, filepath.Join(dst, "2024", "2024-11-30", "IMG_5555.HEIC"))
	assertFileExists(t, filepath.Join(dst, "2024", "2024-11-30", "img_5555.aae"))
}
