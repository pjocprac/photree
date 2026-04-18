package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrNonInteractive は stdin が TTY でない (pipe/redirect/file) のに --yes も無い場合に返す。
var ErrNonInteractive = errors.New("stdin is not a terminal and --yes was not provided")

// IsTerminalFunc は IsTerminal の実装をテストから差し替えるためのフック。
// デフォルトは defaultIsTerminal (stdin が *os.File の CharDevice かを見る)。
var IsTerminalFunc = defaultIsTerminal

// IsTerminal は r が TTY かどうかを返す。IsTerminalFunc を経由するので
// テスト時は IsTerminalFunc を差し替えて TTY 判定を強制できる。
func IsTerminal(r io.Reader) bool {
	return IsTerminalFunc(r)
}

func defaultIsTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	return fileIsCharDevice(f)
}

// IsTerminalWriterFunc は Writer (stdout/stderr) が TTY かを判定するテスト用フック。
var IsTerminalWriterFunc = defaultIsTerminalWriter

// IsTerminalWriter は w が TTY か (Writer 側で `\r` などが効くか) を返す。
func IsTerminalWriter(w io.Writer) bool {
	return IsTerminalWriterFunc(w)
}

func defaultIsTerminalWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return fileIsCharDevice(f)
}

func fileIsCharDevice(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// ConfirmRunRequest は確認プロンプトに必要な情報をまとめる。
type ConfirmRunRequest struct {
	ResolvedSrc string
	Target      *TargetResolution
}

// RenderConfirmBlock は prompt 表示行の本文部 (Proceed?... の手前まで) を文字列スライスで返す。
// target 未存在なら、"to:" 行の下にキャレット行を挟む (FR-037)。
func RenderConfirmBlock(req ConfirmRunRequest) []string {
	indent := "  to:   "
	lines := []string{
		"Run import:",
		"  from: " + req.ResolvedSrc,
		indent + req.Target.Resolved,
	}
	if !req.Target.Exists {
		if caret := buildCaretLine(indent, req.Target.Resolved, req.Target.ExistingAncestor); caret != "" {
			lines = append(lines, caret)
		}
	}
	return lines
}

// buildCaretLine は "to: " 行の下に描画するキャレット行を組み立てる。
// existing/remainder が target から導けない場合は空文字列を返す (描画しない)。
func buildCaretLine(indent, target, existing string) string {
	sep := string(filepath.Separator)
	existingWithSep := existing
	if !strings.HasSuffix(existingWithSep, sep) {
		existingWithSep += sep
	}
	if !strings.HasPrefix(target, existingWithSep) {
		return ""
	}
	remainder := target[len(existingWithSep):]
	if remainder == "" {
		return ""
	}
	pad := strings.Repeat(" ", len(indent)+len(existingWithSep))
	carets := strings.Repeat("^", len(remainder))
	return pad + carets + " to create"
}

// PromptText は "[Y/n]" で終わる問いかけ行を返す。target の存在有無で文言を切り替える。
func PromptText(target *TargetResolution) string {
	if target.Exists {
		return "Proceed? [Y/n] "
	}
	return "Proceed and create missing directories? [Y/n] "
}

// Confirm は stdin から 1 行読み、Yes/No を判定する。空行はデフォルト Yes。
// stdout 側に prompt は呼び出し元が既に書いている想定 (本関数は stdin 読み取りのみ)。
func Confirm(in io.Reader) (bool, error) {
	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	line = strings.TrimSpace(strings.ToLower(line))
	switch line {
	case "", "y", "yes":
		return true, nil
	case "n", "no":
		return false, nil
	default:
		// 曖昧な入力は慎重側 (no) に倒す。ユーザは実行しないと判断したと扱う。
		return false, fmt.Errorf("unrecognized answer %q (expected y/n)", line)
	}
}
