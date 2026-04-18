package importer

import (
	"context"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
)

// SetupSignalHandler は SIGINT (Ctrl+C) をハンドルする context を返す。
//
// FR-034:
//   - 1 回目の SIGINT: 返した context が cancel される (ワーカーは in-flight を完結させて停止する想定)
//   - 2 回目の SIGINT: exitHard() が呼ばれる。デフォルトは os.Exit(130)
//
// 呼び出し側は返された stop() を defer で呼んで signal.Stop を実行すること。
func SetupSignalHandler(parent context.Context) (ctx context.Context, stop func()) {
	return SetupSignalHandlerWithExit(parent, func() { os.Exit(130) })
}

// SetupSignalHandlerWithExit は exitHard をテスト等で差し替えたい場合に使う。
func SetupSignalHandlerWithExit(parent context.Context, exitHard func()) (ctx context.Context, stop func()) {
	ctx, cancel := context.WithCancel(parent)
	sig := make(chan os.Signal, 2)
	signal.Notify(sig, os.Interrupt, syscall.SIGINT)

	var count atomic.Int32

	go func() {
		for range sig {
			if count.Add(1) == 1 {
				cancel()
				continue
			}
			// 2 回目以降は即時強制終了。
			exitHard()
		}
	}()

	stop = func() {
		signal.Stop(sig)
		close(sig)
		cancel()
	}
	return ctx, stop
}
