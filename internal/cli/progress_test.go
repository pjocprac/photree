package cli

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestProgressBar_RenderAfterInc(t *testing.T) {
	var buf bytes.Buffer
	p := NewProgressBar(&buf)
	p.SetTotal(10)
	defer p.Stop()

	p.Inc()
	p.Inc()
	p.Inc()
	// 直接 Render を呼んで出力を検証 (ticker に依存しない)
	p.Render()

	out := buf.String()
	if !strings.Contains(out, "\r") {
		t.Errorf("expected carriage return: %q", out)
	}
	if !strings.Contains(out, "3/10 files") {
		t.Errorf("expected '3/10 files': %q", out)
	}
	if !strings.Contains(out, "(30%)") {
		t.Errorf("expected '(30%%)': %q", out)
	}
}

func TestProgressBar_ZeroTotal(t *testing.T) {
	var buf bytes.Buffer
	p := NewProgressBar(&buf)
	p.SetTotal(0)
	defer p.Stop()
	p.Render()
	// 0/0 files (0%) が出る (division by zero にならない)
	if !strings.Contains(buf.String(), "0/0 files (0%)") {
		t.Errorf("got %q", buf.String())
	}
}

func TestProgressBar_StopClearsLine(t *testing.T) {
	var buf bytes.Buffer
	p := NewProgressBar(&buf)
	p.SetTotal(5)
	p.Inc()
	p.Render()
	p.Stop()
	// 最後の出力が \r + spaces + \r で終わる (クリアされている)
	tail := buf.String()
	if !strings.HasSuffix(tail, "\r") {
		t.Errorf("stop should end with carriage return: %q", tail)
	}
}

func TestProgressBar_ConcurrentInc(t *testing.T) {
	var buf bytes.Buffer
	p := newProgressBarWithTick(&buf, 10*time.Millisecond)
	p.SetTotal(1000)
	defer p.Stop()

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				p.Inc()
			}
		}()
	}
	wg.Wait()

	// ticker が走っていなくても Render を直接呼んで最終状態を確認
	buf.Reset()
	p.Render()
	out := buf.String()
	if !strings.Contains(out, "1000/1000 files") {
		t.Errorf("expected full count after concurrent Inc: %q", out)
	}
}

func TestProgressBar_StopSafeWithoutSetTotal(t *testing.T) {
	// SetTotal 未呼び出しでも Stop で panic しない
	var buf bytes.Buffer
	p := NewProgressBar(&buf)
	p.Stop()
	p.Stop() // double stop も OK
}

func TestIsTerminalWriter_NonFile(t *testing.T) {
	var buf bytes.Buffer
	if IsTerminalWriter(&buf) {
		t.Error("bytes.Buffer should not be a TTY")
	}
}
