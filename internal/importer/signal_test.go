package importer

import (
	"context"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestSetupSignalHandler_FirstSIGINTCancels(t *testing.T) {
	var exited atomic.Bool
	ctx, stop := SetupSignalHandlerWithExit(context.Background(), func() {
		exited.Store(true)
	})
	defer stop()

	// 自分自身に SIGINT を送る
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatalf("kill: %v", err)
	}

	select {
	case <-ctx.Done():
		// ok
	case <-time.After(2 * time.Second):
		t.Fatal("context not cancelled after first SIGINT")
	}
	if exited.Load() {
		t.Error("exitHard should not run on first SIGINT")
	}
}

func TestSetupSignalHandler_SecondSIGINTExits(t *testing.T) {
	var exited atomic.Bool
	_, stop := SetupSignalHandlerWithExit(context.Background(), func() {
		exited.Store(true)
	})
	defer stop()

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatalf("kill (first): %v", err)
	}
	// cancel が伝搬するのを少し待つ
	time.Sleep(100 * time.Millisecond)
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatalf("kill (second): %v", err)
	}

	deadline := time.After(2 * time.Second)
	for !exited.Load() {
		select {
		case <-deadline:
			t.Fatal("exitHard did not run after second SIGINT")
		default:
			time.Sleep(20 * time.Millisecond)
		}
	}
}
