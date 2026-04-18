package mover

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMove_SameFS(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src.txt")
	dst := filepath.Join(root, "subdir", "dst.txt")
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		t.Fatal(err)
	}
	content := []byte("hello photree")
	if err := os.WriteFile(src, content, 0644); err != nil {
		t.Fatal(err)
	}
	// mtime を 2025-03-14 にセット
	want := time.Date(2025, 3, 14, 12, 0, 0, 0, time.Local)
	if err := os.Chtimes(src, want, want); err != nil {
		t.Fatal(err)
	}

	if err := Move(src, dst); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("src should not exist after move")
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Errorf("content mismatch: got %q", got)
	}
	// mtime 保持 (FR-035): os.Rename は同一 FS では OS が保持するので確認のみ
	dstInfo, _ := os.Stat(dst)
	if !dstInfo.ModTime().Equal(want) {
		t.Errorf("mtime not preserved: got %v want %v", dstInfo.ModTime(), want)
	}
}

func TestCrossFSMove_Simulated(t *testing.T) {
	// 本物の別 FS を用意できないので、crossFSMove を直接呼んで同一 FS 上で検証。
	// 中身のロジック (copy + fsync + chtimes + remove) は別 FS でも同じ。
	root := t.TempDir()
	src := filepath.Join(root, "src.bin")
	dst := filepath.Join(root, "dst.bin")
	content := []byte("binary data \x00\xff")
	if err := os.WriteFile(src, content, 0644); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2024, 12, 1, 8, 0, 0, 0, time.Local)
	if err := os.Chtimes(src, want, want); err != nil {
		t.Fatal(err)
	}

	if err := crossFSMove(src, dst); err != nil {
		t.Fatalf("crossFSMove: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Error("src should be removed")
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Errorf("content mismatch")
	}
	dstInfo, _ := os.Stat(dst)
	if !dstInfo.ModTime().Equal(want) {
		t.Errorf("mtime not preserved: got %v want %v", dstInfo.ModTime(), want)
	}
}

func TestCrossFSMove_DestExists(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src.txt")
	dst := filepath.Join(root, "dst.txt")
	if err := os.WriteFile(src, []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("existing"), 0644); err != nil {
		t.Fatal(err)
	}
	// O_EXCL で失敗するはず
	if err := crossFSMove(src, dst); err == nil {
		t.Fatal("expected error when dst exists")
	}
	// src は無変更であるべき
	got, _ := os.ReadFile(src)
	if string(got) != "new" {
		t.Errorf("src should be unchanged, got %q", got)
	}
	// dst も元のまま
	gotDst, _ := os.ReadFile(dst)
	if string(gotDst) != "existing" {
		t.Errorf("dst should be unchanged, got %q", gotDst)
	}
}

func TestBuildSlot_Day(t *testing.T) {
	date := time.Date(2025, 3, 14, 12, 34, 56, 0, time.Local)
	slot := BuildSlot("/target", date, "IMG_1234.HEIC", GranularityDay)
	if slot.Year != "2025" || slot.Day != "2025-03-14" {
		t.Errorf("day granularity: %+v", slot)
	}
	if slot.RelativePath() != filepath.Join("2025", "2025-03-14", "IMG_1234.HEIC") {
		t.Errorf("RelativePath: %q", slot.RelativePath())
	}
}

func TestBuildSlot_Month(t *testing.T) {
	date := time.Date(2025, 3, 14, 12, 34, 56, 0, time.Local)
	slot := BuildSlot("/target", date, "IMG_1234.HEIC", GranularityMonth)
	if slot.Year != "2025" || slot.Day != "2025-03" {
		t.Errorf("month granularity: %+v", slot)
	}
	if slot.RelativePath() != filepath.Join("2025", "2025-03", "IMG_1234.HEIC") {
		t.Errorf("RelativePath: %q", slot.RelativePath())
	}
}

func TestBuildSlot_Year(t *testing.T) {
	date := time.Date(2025, 3, 14, 12, 34, 56, 0, time.Local)
	slot := BuildSlot("/target", date, "IMG_1234.HEIC", GranularityYear)
	if slot.Year != "2025" || slot.Day != "" {
		t.Errorf("year granularity: %+v", slot)
	}
	if slot.RelativePath() != filepath.Join("2025", "IMG_1234.HEIC") {
		t.Errorf("RelativePath: %q", slot.RelativePath())
	}
	if slot.DirPath() != filepath.Join("/target", "2025") {
		t.Errorf("DirPath: %q", slot.DirPath())
	}
}

func TestParseGranularity(t *testing.T) {
	cases := map[string]Granularity{
		"":      GranularityDay,
		"day":   GranularityDay,
		"month": GranularityMonth,
		"year":  GranularityYear,
	}
	for s, want := range cases {
		got, err := ParseGranularity(s)
		if err != nil {
			t.Errorf("ParseGranularity(%q): unexpected error %v", s, err)
		}
		if got != want {
			t.Errorf("ParseGranularity(%q): got %d want %d", s, got, want)
		}
	}
	if _, err := ParseGranularity("hour"); err == nil {
		t.Error("expected error for unknown granularity")
	}
}

func TestCopy_PreservesSource(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src.txt")
	dst := filepath.Join(root, "dst.txt")
	content := []byte("copy content")
	if err := os.WriteFile(src, content, 0644); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2025, 3, 14, 12, 0, 0, 0, time.Local)
	if err := os.Chtimes(src, want, want); err != nil {
		t.Fatal(err)
	}

	if err := Copy(src, dst); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	// src 残存
	if _, err := os.Stat(src); err != nil {
		t.Errorf("source should remain: %v", err)
	}
	// dst 存在 + 内容一致
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Errorf("content mismatch: got %q", got)
	}
	// mtime 復元
	info, _ := os.Stat(dst)
	if !info.ModTime().Equal(want) {
		t.Errorf("mtime not preserved: got %v want %v", info.ModTime(), want)
	}
}

func TestCopy_DstExists(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src.txt")
	dst := filepath.Join(root, "dst.txt")
	if err := os.WriteFile(src, []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("existing"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Copy(src, dst); err == nil {
		t.Fatal("expected error when dst exists")
	}
	// src/dst 両方不変
	if got, _ := os.ReadFile(src); string(got) != "new" {
		t.Errorf("src changed: %q", got)
	}
	if got, _ := os.ReadFile(dst); string(got) != "existing" {
		t.Errorf("dst changed: %q", got)
	}
}
