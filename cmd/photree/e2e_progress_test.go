package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pjocprac/photree/internal/cli"
)

// forceTTYWriter は cli.IsTerminalWriterFunc を差し替え、bytes.Buffer などを
// TTY として扱わせる (テスト用)。
func forceTTYWriter(t *testing.T, val bool) {
	t.Helper()
	prev := cli.IsTerminalWriterFunc
	cli.IsTerminalWriterFunc = func(io.Writer) bool { return val }
	t.Cleanup(func() { cli.IsTerminalWriterFunc = prev })
}

// Test_Progress_NonTTY: --progress でも stderr が非 TTY なら進捗は出ない
// (但しコマンド自体は成功する)。
func Test_Progress_NonTTY(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:03:14 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "--progress", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	// 非 TTY なので進捗行は出ない (stderr はエラー時のみ使う想定)
	if strings.Contains(stderr.String(), "files") {
		t.Errorf("progress should not render on non-TTY stderr: %q", stderr.String())
	}
	assertFileExists(t, filepath.Join(dst, "2025", "2025-03-14", "IMG.jpg"))
}

// Test_Progress_TTYRendersProgress: TTY 強制 + --progress で stderr に進捗が出る。
func Test_Progress_TTYRendersProgress(t *testing.T) {
	forceTTYWriter(t, true)

	src := t.TempDir()
	dst := t.TempDir()
	// 複数ファイルで ticker が 1 回以上発火するだけの時間を確保
	for i := 0; i < 10; i++ {
		writeFile(t, filepath.Join(src, makeTestName(i)), buildJPEGWithEXIF(t, "2025:03:14 12:00:00"))
	}

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "--progress", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	errOut := stderr.String()
	// ticker は 250ms なので 10 ファイルの処理では発火しない可能性がある。
	// しかし Stop() の最後のクリア行 "\r...\r" は必ず書き込まれる (総バッファに \r が含まれる)。
	if !strings.Contains(errOut, "\r") {
		t.Errorf("expected carriage return in stderr (progress clear): %q", errOut)
	}
}

// Test_Progress_DryRunSuppressed: dry-run では --progress を付けても進捗を描かない。
func Test_Progress_DryRunSuppressed(t *testing.T) {
	forceTTYWriter(t, true)
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:03:14 12:00:00"))

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-n", "--progress", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if strings.Contains(stderr.String(), "\r") {
		t.Errorf("progress should not render in dry-run: %q", stderr.String())
	}
}

func makeTestName(i int) string {
	// IMG_000.jpg 〜 IMG_999.jpg
	b := []byte("IMG_000.jpg")
	for j := 6; j >= 4; j-- {
		b[j] = byte('0' + i%10)
		i /= 10
	}
	return string(b)
}
