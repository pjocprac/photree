package importer

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/pjocprac/photree/internal/cli"
)

// TestMemoryUnder200MB verifies SC-007: 10,000 files 処理時、常駐メモリが 200MB 以内に収まる。
// short モードでは skip (ベンチでは 1 回だけ回す想定)。
func TestMemoryUnder200MB(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in short mode (generates 10k files)")
	}

	const n = 10_000
	src := t.TempDir()
	dst := t.TempDir()
	// 小さなファイル 10k 個を生成 (各 ~300 bytes)。
	tiny := buildJPEGWithExif(buildTinyTIFF(), 2025, 1, 1)
	for i := 0; i < n; i++ {
		name := filepath.Join(src, makeName(i))
		if err := os.WriteFile(name, tiny, 0644); err != nil {
			t.Fatal(err)
		}
	}

	// ベースラインメモリ
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	cfg := RunConfig{Source: src, Target: dst, Jobs: runtime.NumCPU()}
	var stdout, stderr bytes.Buffer
	out := cli.NewWithWriters(&stdout, &stderr)
	summary, err := Run(context.Background(), cfg, out)
	if err != nil {
		t.Fatalf("Run: %v (stderr=%s)", err, stderr.String())
	}
	if summary.Moved+summary.Failed+summary.SkippedDup != n {
		t.Errorf("tally off: %+v", summary)
	}

	// 実行直後のヒープ最大を近似: ReadMemStats の HeapAlloc + Sys。
	// ピーク値そのものは runtime に出ないので、Sys (プロセスが OS から取った総バイト数)
	// を使って上限を確認する。
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	const limit = 200 * 1024 * 1024 // 200 MB
	if after.Sys > limit {
		t.Errorf("Sys memory exceeded 200MB: got %d bytes (before=%d)", after.Sys, before.Sys)
	}
	t.Logf("Sys memory: before=%d after=%d (<=200MB limit=%d)", before.Sys, after.Sys, limit)
}

func makeName(i int) string {
	// IMG_00000.jpg ... IMG_09999.jpg
	b := []byte("IMG_00000.jpg")
	for j := 8; j >= 4; j-- {
		b[j] = byte('0' + i%10)
		i /= 10
	}
	return string(b)
}
