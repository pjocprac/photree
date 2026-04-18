package importer

import (
	"context"
	"fmt"
	"sync"

	"github.com/pjocprac/photree/internal/scanner"
)

// Output は importer から stdout/stderr へ書き出すためのインターフェース。
// cli.Output を受け渡すために定義 (cli → importer の import サイクル回避)。
type Output interface {
	Printf(format string, a ...any)
	Println(a ...any)
	Errorf(format string, a ...any)
	Errorln(a ...any)
}

// RunConfig は 1 回の取り込み実行の設定。cli.Config から main.go が組み立てる。
type RunConfig struct {
	Source    string // 解決後絶対パス
	Target    string // 解決後絶対パス
	Jobs      int
	DryRun    bool
	Verbose   bool
	Recursive bool
}

// Run は scanner → worker pool → mover の取り込みパイプラインを実行する。
// 戻り値は Summary (Moved/SkippedDup/Failed/Interrupted を集計したもの) と
// 全ファイル成功なら nil、失敗があれば fmt.Errorf ラップしたエラー。
// エラーを返しても Summary は有効 (途中集計を保持)。
func Run(ctx context.Context, cfg RunConfig, output Output) (Summary, error) {
	files, err := scanner.ScanFlat(cfg.Source)
	if err != nil {
		return Summary{DryRun: cfg.DryRun}, fmt.Errorf("scan: %w", err)
	}

	summary := Summary{DryRun: cfg.DryRun}
	resultCh := make(chan Result, cfg.Jobs*2)

	// 結果集約ゴルーチン: 出力と集計を担当。
	var collectorWG sync.WaitGroup
	collectorWG.Add(1)
	go func() {
		defer collectorWG.Done()
		for r := range resultCh {
			reportResult(output, cfg, r)
			switch r.Outcome {
			case OutcomeMoved, OutcomeRenamed:
				summary.Moved++
			case OutcomeSkippedDup:
				summary.SkippedDup++
			case OutcomeFailed:
				summary.Failed++
			}
		}
	}()

	pool := NewPool[*scanner.MediaFile](cfg.Jobs, func(ctx context.Context, mf *scanner.MediaFile) {
		resultCh <- processFile(ctx, cfg, mf)
	})
	pool.Start(ctx)

	for _, f := range files {
		if !pool.Submit(ctx, f) {
			break
		}
	}
	pool.Close()
	pool.Wait()
	close(resultCh)
	collectorWG.Wait()

	if ctx.Err() != nil {
		summary.Interrupted = true
	}
	if summary.Failed > 0 {
		return summary, fmt.Errorf("%d file(s) failed", summary.Failed)
	}
	return summary, nil
}

// reportResult は Result を 1 行 stdout/stderr に書き出す。
func reportResult(output Output, cfg RunConfig, r Result) {
	name := r.File.Name()

	if r.Outcome == OutcomeFailed {
		output.Errorf("%s: %s\n", name, r.Err)
		return
	}

	rel := r.Slot.RelativePath()
	// 最終パスが Slot.FullPath と違う場合 (衝突リネーム、US3 以降) は別名で報告する。
	if r.FinalPath != "" && r.FinalPath != r.Slot.FullPath() {
		// US3 で実装: 現状このブランチは通らない
		rel = relativeToTarget(cfg.Target, r.FinalPath)
	}

	verboseSuffix := ""
	if cfg.Verbose {
		verboseSuffix = fmt.Sprintf(" [%s]", r.Capture.Source)
	}

	if cfg.DryRun {
		output.Printf("[dry-run] %s -> %s%s\n", name, rel, verboseSuffix)
		return
	}
	output.Printf("%s ==> %s%s\n", name, rel, verboseSuffix)
}

// relativeToTarget は target 配下のパスを target 相対 (例: "2025/2025.03.14/IMG.jpg") にする。
func relativeToTarget(target, fullPath string) string {
	if len(fullPath) > len(target)+1 && fullPath[:len(target)] == target && fullPath[len(target)] == '/' {
		return fullPath[len(target)+1:]
	}
	return fullPath
}
