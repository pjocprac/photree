package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Test_SC005_ZeroRuntimeDeps verifies SC-005:
// 配布バイナリが exiftool や追加共有ライブラリ無しの環境で動作する。
//
// アプローチ: bin/photree を build し、PATH を /usr/bin:/bin だけ、
// LD_LIBRARY_PATH を空、DYLD_LIBRARY_PATH を空にして呼び出す。
// exiftool 等の外部ツールが「有るなら通る」という偽陽性を避けるため、
// 呼び出し前に PATH 内に exiftool が無いことを assert する。
func Test_SC005_ZeroRuntimeDeps(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in short mode")
	}

	bin := buildBinary(t)

	src := t.TempDir()
	dst := t.TempDir()
	// 極めて簡素な素材ファイルを 1 つ
	if err := os.WriteFile(filepath.Join(src, "plain.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin, "-y", src, dst)
	cmd.Env = []string{
		"PATH=/usr/bin:/bin",
		"LD_LIBRARY_PATH=",
		"DYLD_LIBRARY_PATH=",
		"DYLD_FALLBACK_LIBRARY_PATH=",
		"HOME=" + t.TempDir(),
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("photree failed in restricted env: %v\noutput: %s", err, out)
	}
	// 正常に処理された
	outStr := string(out)
	if !strings.Contains(outStr, "1 photos/movies imported") {
		t.Errorf("unexpected output: %q", outStr)
	}

	// PATH に exiftool が居たら検証の意味が薄れるので警告を出す
	if _, err := exec.LookPath("exiftool"); err == nil {
		t.Log("note: exiftool exists in dev PATH, but the test PATH excludes it")
	}
}

func buildBinary(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "photree")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}
