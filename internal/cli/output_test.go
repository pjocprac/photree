package cli

import (
	"bytes"
	"strings"
	"sync"
	"testing"
)

func TestOutput_LineAtomicity(t *testing.T) {
	var buf safeBuffer
	out := NewWithWriters(&buf, &buf)

	const workers = 16
	const linesPerWorker = 100
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		w := w
		go func() {
			defer wg.Done()
			for i := 0; i < linesPerWorker; i++ {
				out.Println("worker", w, "iter", i)
			}
		}()
	}
	wg.Wait()

	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if got, want := len(lines), workers*linesPerWorker; got != want {
		t.Fatalf("line count: got %d want %d", got, want)
	}
	for _, l := range lines {
		// 期待形式: "worker N iter M" が壊れていないこと
		if !strings.HasPrefix(l, "worker ") || !strings.Contains(l, " iter ") {
			t.Errorf("corrupted line: %q", l)
		}
	}
}

func TestOutput_StdoutStderrSeparate(t *testing.T) {
	var out, errBuf bytes.Buffer
	o := NewWithWriters(&out, &errBuf)

	o.Println("hello stdout")
	o.Errorln("hello stderr")

	if got := out.String(); got != "hello stdout\n" {
		t.Errorf("stdout: got %q", got)
	}
	if got := errBuf.String(); got != "hello stderr\n" {
		t.Errorf("stderr: got %q", got)
	}
}

// safeBuffer は並列書き込み用の bytes.Buffer ラッパー。
// Output 側が内部で Lock しているので Write は実際には並列発火しないが、
// テストの正しさのために念のため排他を入れる。
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
