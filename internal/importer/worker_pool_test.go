package importer

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestPool_RunsJobsInParallel(t *testing.T) {
	var counter atomic.Int32
	p := NewPool[int](4, func(_ context.Context, _ int) {
		counter.Add(1)
	})
	p.Start(context.Background())
	ctx := context.Background()
	for i := 0; i < 100; i++ {
		if !p.Submit(ctx, i) {
			t.Fatal("Submit returned false unexpectedly")
		}
	}
	p.Close()
	p.Wait()
	if got := counter.Load(); got != 100 {
		t.Errorf("counter: got %d want 100", got)
	}
}

func TestPool_StopsOnCancel(t *testing.T) {
	var processed atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	p := NewPool[int](2, func(ctx context.Context, _ int) {
		// 遅いジョブを模す
		select {
		case <-time.After(50 * time.Millisecond):
			processed.Add(1)
		case <-ctx.Done():
		}
	})
	p.Start(ctx)

	// 大量投入
	go func() {
		for i := 0; i < 1000; i++ {
			if !p.Submit(ctx, i) {
				return
			}
		}
		p.Close()
	}()

	time.Sleep(30 * time.Millisecond)
	cancel()
	p.Wait()

	// cancel 後もキューに残ってた job は ctx.Err() を見てスキップされる。
	// なので processed は 1000 未満になるはず。
	if got := processed.Load(); got >= 1000 {
		t.Errorf("expected early stop, got %d", got)
	}
}
