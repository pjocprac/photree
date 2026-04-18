package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pjocprac/photree/internal/cli"
)

// forceTTY は当該テストの間だけ cli.IsTerminalFunc を差し替え、
// stdin が *os.File でなくても TTY として扱わせる。
func forceTTY(t *testing.T, val bool) {
	t.Helper()
	prev := cli.IsTerminalFunc
	cli.IsTerminalFunc = func(io.Reader) bool { return val }
	t.Cleanup(func() { cli.IsTerminalFunc = prev })
}

// Test_Confirm_YesAccepted: stdin に "y\n" を流すと実行される。
func Test_Confirm_YesAccepted(t *testing.T) {
	forceTTY(t, true)
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:03:14 12:00:00"))

	var stdout, stderr bytes.Buffer
	stdin := newFakeTTY("y\n")
	if exit := run("photree", []string{src, dst}, stdin, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	assertFileExists(t, filepath.Join(dst, "2025", "2025-03-14", "IMG.jpg"))

	out := stdout.String()
	if !strings.Contains(out, "Run import:") || !strings.Contains(out, "Proceed? [Y/n]") {
		t.Errorf("expected confirm prompt: %q", out)
	}
}

// Test_Confirm_EnterDefaultsYes: 空 Enter (改行のみ) で Yes 扱い。
func Test_Confirm_EnterDefaultsYes(t *testing.T) {
	forceTTY(t, true)
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:04:05 12:00:00"))

	var stdout, stderr bytes.Buffer
	stdin := newFakeTTY("\n")
	if exit := run("photree", []string{src, dst}, stdin, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	assertFileExists(t, filepath.Join(dst, "2025", "2025-04-05", "IMG.jpg"))
}

// Test_Confirm_NoAborts: "n\n" で中止し exit 0、ファイルは動かない。
func Test_Confirm_NoAborts(t *testing.T) {
	forceTTY(t, true)
	src := t.TempDir()
	dst := t.TempDir()
	path := filepath.Join(src, "IMG.jpg")
	writeFile(t, path, buildJPEGWithEXIF(t, "2025:05:06 12:00:00"))

	var stdout, stderr bytes.Buffer
	stdin := newFakeTTY("n\n")
	if exit := run("photree", []string{src, dst}, stdin, &stdout, &stderr); exit != 0 {
		t.Fatalf("expected exit 0 on user abort, got %d", exit)
	}
	// ファイルは source に残る
	if _, err := os.Stat(path); err != nil {
		t.Errorf("source file should remain after abort: %v", err)
	}
	if !strings.Contains(stdout.String(), "Aborted.") {
		t.Errorf("expected 'Aborted.' message: %q", stdout.String())
	}
}

// Test_Confirm_NonTTYWithoutYesRejected: 非 TTY (bytes.Buffer) で --yes 無しは exit 2。
func Test_Confirm_NonTTYWithoutYesRejected(t *testing.T) {
	forceTTY(t, false) // 明示的に非 TTY 扱い
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:06:07 12:00:00"))

	var stdout, stderr bytes.Buffer
	stdin := bytes.NewBufferString("") // 非 TTY
	exit := run("photree", []string{src, dst}, stdin, &stdout, &stderr)
	if exit != 2 {
		t.Errorf("exit: got %d want 2", exit)
	}
	if !strings.Contains(stderr.String(), "not a terminal") {
		t.Errorf("stderr should explain non-TTY rejection: %q", stderr.String())
	}
}

// Test_Confirm_YesFlagSkipsPrompt: -y で prompt をスキップし、stdin は読まれない。
func Test_Confirm_YesFlagSkipsPrompt(t *testing.T) {
	forceTTY(t, true)
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:07:08 12:00:00"))

	var stdout, stderr bytes.Buffer
	stdin := bytes.NewBufferString("") // 空でも -y なので問題ない
	if exit := run("photree", []string{"-y", src, dst}, stdin, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if strings.Contains(stdout.String(), "Proceed?") {
		t.Errorf("prompt should be skipped: %q", stdout.String())
	}
}

// Test_Confirm_DryRunSkipsPrompt: --dry-run は FS を変えないので prompt 無し。
func Test_Confirm_DryRunSkipsPrompt(t *testing.T) {
	forceTTY(t, true)
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:08:09 12:00:00"))

	var stdout, stderr bytes.Buffer
	stdin := bytes.NewBufferString("")
	if exit := run("photree", []string{"-n", src, dst}, stdin, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if strings.Contains(stdout.String(), "Proceed?") {
		t.Errorf("prompt should be skipped in dry-run: %q", stdout.String())
	}
}

// Test_Confirm_TargetMissingCreatedOnYes: target が未存在なら確認後に MkdirAll される。
func Test_Confirm_TargetMissingCreatedOnYes(t *testing.T) {
	forceTTY(t, true)
	parent := t.TempDir()
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:09:10 12:00:00"))

	// 未存在な新規 target
	newTarget := filepath.Join(parent, "new-archive", "2025-photos")
	if _, err := os.Stat(newTarget); err == nil {
		t.Fatal("precondition: target must not exist")
	}

	var stdout, stderr bytes.Buffer
	stdin := newFakeTTY("y\n")
	if exit := run("photree", []string{src, newTarget}, stdin, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	// target が作成されている
	info, err := os.Stat(newTarget)
	if err != nil || !info.IsDir() {
		t.Errorf("target should have been created: %v", err)
	}
	// ファイルも入っている
	assertFileExists(t, filepath.Join(newTarget, "2025", "2025-09-10", "IMG.jpg"))
	// プロンプトにキャレット行と "to create" が含まれる
	out := stdout.String()
	if !strings.Contains(out, "to create") {
		t.Errorf("expected caret line with 'to create': %q", out)
	}
	if !strings.Contains(out, "Proceed and create missing directories? [Y/n]") {
		t.Errorf("expected creation prompt: %q", out)
	}
}

// Test_Confirm_TargetMissingNotCreatedOnNo: 未存在 target に No と答えたら作成されない。
func Test_Confirm_TargetMissingNotCreatedOnNo(t *testing.T) {
	forceTTY(t, true)
	parent := t.TempDir()
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:10:11 12:00:00"))
	newTarget := filepath.Join(parent, "should-not-create")

	var stdout, stderr bytes.Buffer
	stdin := newFakeTTY("n\n")
	if exit := run("photree", []string{src, newTarget}, stdin, &stdout, &stderr); exit != 0 {
		t.Fatalf("expected exit 0 on abort, got %d", exit)
	}
	if _, err := os.Stat(newTarget); err == nil {
		t.Error("target should NOT have been created after user said No")
	}
}

// Test_Confirm_CaretAlignmentMatchesPathLength: キャレット行のカラム位置が "to create" 部分に正確に揃う。
func Test_Confirm_CaretAlignment(t *testing.T) {
	forceTTY(t, true)
	parent := t.TempDir()
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "IMG.jpg"), buildJPEGWithEXIF(t, "2025:11:12 12:00:00"))
	newTarget := filepath.Join(parent, "new", "deep")

	var stdout, stderr bytes.Buffer
	stdin := newFakeTTY("y\n")
	if exit := run("photree", []string{src, newTarget}, stdin, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d", exit)
	}

	lines := strings.Split(stdout.String(), "\n")
	var toLine, caretLine string
	for i, l := range lines {
		if strings.HasPrefix(l, "  to:   ") {
			toLine = l
			if i+1 < len(lines) {
				caretLine = lines[i+1]
			}
			break
		}
	}
	if toLine == "" || caretLine == "" {
		t.Fatalf("could not find to:/caret lines: %q", stdout.String())
	}
	// caret 行の先頭 ^ 位置 = toLine 内の "new" の先頭位置 (parent は既存祖先、new 以降が未存在)
	caretStart := strings.Index(caretLine, "^")
	newStart := strings.Index(toLine, "/new/")
	if caretStart == -1 || newStart == -1 {
		t.Fatalf("caret/new positions not found: to=%q caret=%q", toLine, caretLine)
	}
	// "/new/" の "n" の位置に caret の先頭を合わせたい → newStart + 1
	if caretStart != newStart+1 {
		t.Errorf("caret start: got col %d want col %d (toLine=%q caretLine=%q)",
			caretStart, newStart+1, toLine, caretLine)
	}
	if !strings.Contains(caretLine, " to create") {
		t.Errorf("caret line should end with ' to create': %q", caretLine)
	}
}

// newFakeTTY は stdin にも使える io.Reader を返す (bytes.Buffer ラッパー)。
// forceTTY(t, true) と組み合わせて使えば TTY 判定を通して確認プロンプトを走らせられる。
func newFakeTTY(input string) io.Reader {
	return bytes.NewBufferString(input)
}
