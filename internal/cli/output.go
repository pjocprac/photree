package cli

import (
	"fmt"
	"io"
	"os"
	"sync"
)

// Output は並列書き込み環境で行単位のアトミック性を保証する writer。
// FR-027: per-file の1行が他ワーカーの出力と混ざってはいけない。
//
// stdout と stderr は独立した [sync.Mutex] でガードする。
// (stdout の mutex を stderr の書き込み中に持つと、panic 直前の緊急 stderr ログが
// 詰まる可能性があるため分離。)
type Output struct {
	stdout io.Writer
	stderr io.Writer
	muOut  sync.Mutex
	muErr  sync.Mutex
}

// New は [os.Stdout] と [os.Stderr] を使う標準 Output を返す。
func New() *Output {
	return NewWithWriters(os.Stdout, os.Stderr)
}

// NewWithWriters はテスト等で差し替え可能な writer を受け取る。
func NewWithWriters(stdout, stderr io.Writer) *Output {
	return &Output{stdout: stdout, stderr: stderr}
}

// Printf は stdout に書き込む。改行は呼び出し側で付けること。
// 戻り値は [fmt.Fprintf] のエラー。通常は無視して良い。
func (o *Output) Printf(format string, a ...any) {
	o.muOut.Lock()
	defer o.muOut.Unlock()
	fmt.Fprintf(o.stdout, format, a...)
}

// Println は stdout に1行出力する (末尾に "\n" を付与)。
func (o *Output) Println(a ...any) {
	o.muOut.Lock()
	defer o.muOut.Unlock()
	fmt.Fprintln(o.stdout, a...)
}

// Errorf は stderr に書き込む。改行は呼び出し側で付けること。
func (o *Output) Errorf(format string, a ...any) {
	o.muErr.Lock()
	defer o.muErr.Unlock()
	fmt.Fprintf(o.stderr, format, a...)
}

// Errorln は stderr に1行出力する。
func (o *Output) Errorln(a ...any) {
	o.muErr.Lock()
	defer o.muErr.Unlock()
	fmt.Fprintln(o.stderr, a...)
}
