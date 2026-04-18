package importer

import (
	"context"
	"sync"
)

// Pool は固定サイズのワーカープール。
// ctx が cancel されたら in-flight の job 完了後に exit する。
//
// x/sync/errgroup は stdlib 外なので不採用 (plan.md の Technical Context 参照)。
type Pool[J any] struct {
	workers int
	jobFn   func(ctx context.Context, job J)
	ch      chan J
	wg      sync.WaitGroup
	started bool
	mu      sync.Mutex
}

// NewPool は workers 個のワーカーを持つプールを作る。
// jobFn は各 job を処理する関数。ctx 監視は呼び出し側の責務。
func NewPool[J any](workers int, jobFn func(ctx context.Context, job J)) *Pool[J] {
	if workers < 1 {
		workers = 1
	}
	return &Pool[J]{
		workers: workers,
		jobFn:   jobFn,
		// ワーカー数の倍をバッファ。無駄に大きくしない。
		ch: make(chan J, workers*2),
	}
}

// Start はワーカーを起動する。多重起動は禁止 (panic する)。
func (p *Pool[J]) Start(ctx context.Context) {
	p.mu.Lock()
	if p.started {
		p.mu.Unlock()
		panic("worker pool: Start called twice")
	}
	p.started = true
	p.mu.Unlock()

	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			for {
				select {
				case <-ctx.Done():
					// ctx cancel 後は残タスクを捨てて即 return。
					// in-flight の jobFn は FR-034 に従い呼び出し側で完結させる。
					return
				case job, ok := <-p.ch:
					if !ok {
						return
					}
					p.jobFn(ctx, job)
				}
			}
		}()
	}
}

// Submit は job をキューに入れる。ctx が cancel されていたら drop。
func (p *Pool[J]) Submit(ctx context.Context, job J) bool {
	if ctx.Err() != nil {
		return false
	}
	select {
	case p.ch <- job:
		return true
	case <-ctx.Done():
		return false
	}
}

// Close はこれ以上 job を受け付けなくする。Wait の前に呼ぶ。
func (p *Pool[J]) Close() {
	close(p.ch)
}

// Wait は全ワーカーの終了を待つ。
func (p *Pool[J]) Wait() {
	p.wg.Wait()
}
