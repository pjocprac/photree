package cli

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// ProgressBar は取り込み中に `\r` で stderr を上書きして進捗を表示する (FR-043)。
// 呼び出し元規約: NewProgressBar → SetTotal で total を渡してワーカー起動 → Inc を
// 結果受信ごとに呼ぶ → Stop で行をクリアして goroutine 終了。
//
// 並列安全: SetTotal/Inc/Stop は同時呼び出し可能。
type ProgressBar struct {
	w       io.Writer
	total   atomic.Int64
	done    atomic.Int64
	stop    chan struct{}
	wg      sync.WaitGroup
	started atomic.Bool
	stopped atomic.Bool
	tick    time.Duration
}

// NewProgressBar は 250ms 間隔で render する bar を作る。
func NewProgressBar(w io.Writer) *ProgressBar {
	return newProgressBarWithTick(w, 250*time.Millisecond)
}

// newProgressBarWithTick はテストから tick を短くしたい場合の内部 API。
func newProgressBarWithTick(w io.Writer, tick time.Duration) *ProgressBar {
	return &ProgressBar{w: w, stop: make(chan struct{}), tick: tick}
}

// SetTotal は全件数を設定し、未起動なら render goroutine を起動する。
// 走査中にファイル数が増える場合は複数回呼んでもよい。
func (p *ProgressBar) SetTotal(total int) {
	p.total.Store(int64(total))
	if p.started.CompareAndSwap(false, true) {
		p.wg.Add(1)
		go p.loop()
	}
}

// Inc は完了カウントを 1 増やす (結果受信ごとに呼ぶ)。
func (p *ProgressBar) Inc() {
	p.done.Add(1)
}

// Stop は goroutine を停止し、最後にクリア文字列を出して行を消す。
// 複数回呼ばれても安全。
func (p *ProgressBar) Stop() {
	if !p.stopped.CompareAndSwap(false, true) {
		return
	}
	close(p.stop)
	if p.started.Load() {
		p.wg.Wait()
	}
	p.clear()
}

func (p *ProgressBar) loop() {
	defer p.wg.Done()
	ticker := time.NewTicker(p.tick)
	defer ticker.Stop()
	for {
		select {
		case <-p.stop:
			return
		case <-ticker.C:
			p.Render()
		}
	}
}

// Render は現在の done/total を 1 行に書き出す (`\r` + 固定幅)。
// loop が呼ぶ内部メソッドだがテストから直接呼んでもよい。
func (p *ProgressBar) Render() {
	done := p.done.Load()
	total := p.total.Load()
	percent := 0
	if total > 0 {
		percent = int(done * 100 / total)
	}
	fmt.Fprintf(p.w, "\r%d/%d files (%d%%) ", done, total, percent)
}

func (p *ProgressBar) clear() {
	// `\r` + スペース + `\r` で 1 行クリア。40 文字あれば大半のプログレス行を上書きできる。
	fmt.Fprint(p.w, "\r                                        \r")
}
