package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test_US3_DuplicateIsSkippedAndSourceDeleted は byte-identical 重複で
// source が消え、target が不変であることを検証する (FR-020, SC-003)。
func Test_US3_DuplicateIsSkippedAndSourceDeleted(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// 宛先に既存ファイルを事前配置 (撮影日 2025-03-14)
	preExisting := filepath.Join(dst, "2025", "2025-03-14", "IMG_1234.jpg")
	if err := os.MkdirAll(filepath.Dir(preExisting), 0755); err != nil {
		t.Fatal(err)
	}
	content := buildJPEGWithEXIF(t, "2025:03:14 12:00:00")
	writeFile(t, preExisting, content)
	targetHashBefore := sha256sum(t, preExisting)

	// source に同内容のファイルを置く
	incoming := filepath.Join(src, "IMG_1234.jpg")
	writeFile(t, incoming, content)

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	// target は不変 (hash 一致、SC-003)
	if got := sha256sum(t, preExisting); got != targetHashBefore {
		t.Error("target file changed")
	}
	// source 側は削除されている
	if _, err := os.Stat(incoming); !os.IsNotExist(err) {
		t.Error("source file should be deleted as duplicate")
	}
	// サマリ行 (FR-027)
	if !strings.Contains(stdout.String(), "0 photos/movies imported (1 skipped as duplicates)") {
		t.Errorf("summary: %q", stdout.String())
	}
	// SKIP 出力
	if !strings.Contains(stdout.String(), "SKIP (duplicate of existing)") {
		t.Errorf("expected SKIP output, got: %q", stdout.String())
	}
}

// Test_US3_DifferentContentRenamedWithSuffix は同名別内容で -N リネームが効くこと。
func Test_US3_DifferentContentRenamedWithSuffix(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// 既存 IMG_1234.jpg (撮影日 2025-03-14、別内容 A)
	targetDir := filepath.Join(dst, "2025", "2025-03-14")
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		t.Fatal(err)
	}
	existing := buildJPEGWithEXIF(t, "2025:03:14 12:00:00")
	existingHash := sha256Bytes(existing)
	writeFile(t, filepath.Join(targetDir, "IMG_1234.jpg"), existing)

	// incoming: 同じ撮影日だが内容を変えるために画像をちょっと長くする
	incomingContent := append([]byte{}, existing...)
	incomingContent = append(incomingContent, []byte("extra trailer")...)
	incoming := filepath.Join(src, "IMG_1234.jpg")
	writeFile(t, incoming, incomingContent)

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	// 既存は byte-identical のはず (SC-004: 上書きなし)
	if got := sha256sum(t, filepath.Join(targetDir, "IMG_1234.jpg")); got != existingHash {
		t.Error("existing target file was overwritten")
	}
	// incoming は IMG_1234-2.jpg に入っている
	assertFileExists(t, filepath.Join(targetDir, "IMG_1234-2.jpg"))
	// source は空
	if _, err := os.Stat(incoming); !os.IsNotExist(err) {
		t.Error("source should be moved away")
	}
	// 出力に "(renamed: collision)" が含まれる
	if !strings.Contains(stdout.String(), "(renamed: collision)") {
		t.Errorf("expected collision rename label, got: %q", stdout.String())
	}
}

// Test_US3_SuffixChain は -2,-3,-4 … と連鎖するケースを検証する。
func Test_US3_SuffixChain(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	dir := filepath.Join(dst, "2025", "2025-03-14")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	// 3 つの既存ファイル、それぞれ別内容
	for i, stem := range []string{"IMG_1234", "IMG_1234-2", "IMG_1234-3"} {
		writeFile(t, filepath.Join(dir, stem+".jpg"), []byte{byte(i)})
	}

	// incoming: 同じ撮影日 (2025-03-14) で別内容
	content := buildJPEGWithEXIF(t, "2025:03:14 12:00:00")
	incoming := filepath.Join(src, "IMG_1234.jpg")
	writeFile(t, incoming, content)

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	assertFileExists(t, filepath.Join(dir, "IMG_1234-4.jpg"))
}

// Test_US3_IdempotentRerun: SC-003: 同じ source/target に対して重ねて実行しても
// target は不変、source は空に収束する。
func Test_US3_IdempotentRerun(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	content := buildJPEGWithEXIF(t, "2025:03:14 12:00:00")
	writeFile(t, filepath.Join(src, "IMG_5555.jpg"), content)

	// 初回
	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("first run failed: %v", stderr.String())
	}
	target := filepath.Join(dst, "2025", "2025-03-14", "IMG_5555.jpg")
	hashAfterFirst := sha256sum(t, target)

	// 同じファイルを再度 source に置いて再実行
	writeFile(t, filepath.Join(src, "IMG_5555.jpg"), content)
	stdout.Reset()
	stderr.Reset()
	if exit := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("second run failed: %v", stderr.String())
	}

	// target は不変
	if got := sha256sum(t, target); got != hashAfterFirst {
		t.Error("target changed between runs (non-idempotent)")
	}
	// source は空
	entries, _ := os.ReadDir(src)
	if len(entries) != 0 {
		t.Errorf("source should be empty after duplicate, got %d entries", len(entries))
	}
}

func sha256sum(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}

func sha256Bytes(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
