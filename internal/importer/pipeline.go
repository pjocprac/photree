package importer

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/pjocprac/photree/internal/mover"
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
	Source      string // 解決後絶対パス
	Target      string // 解決後絶対パス
	Jobs        int
	DryRun      bool
	Verbose     bool
	Recursive   bool
	Quiet       bool              // FR-039: per-file 行を抑止
	Copy        bool              // FR-040: move ではなく copy
	Granularity mover.Granularity // FR-041: 宛先の粒度 (既定 GranularityDay)
	Progress    Progress          // FR-043: 進捗 bar (nil なら noop)
}

// Run は scanner → worker pool → mover の取り込みパイプラインを実行する。
// 戻り値は Summary (Moved/SkippedDup/Failed/Interrupted を集計したもの) と
// 全ファイル成功なら nil、失敗があれば fmt.Errorf ラップしたエラー。
// エラーを返しても Summary は有効 (途中集計を保持)。
func Run(ctx context.Context, cfg RunConfig, output Output) (Summary, error) {
	var files []*scanner.MediaFile
	var err error
	if cfg.Recursive {
		files, err = scanner.ScanRecursive(cfg.Source, cfg.Target)
	} else {
		files, err = scanner.ScanFlat(cfg.Source)
	}
	if err != nil {
		return Summary{DryRun: cfg.DryRun}, fmt.Errorf("scan: %w", err)
	}
	// US2: .AAE を同じ親ディレクトリ内のペア画像と結合する (FR-016)。
	// 再帰モード時もペアリングは親ディレクトリ単位 (別サブディレクトリをまたがない) で動く。
	scanner.PairAAE(files)
	// FR-042: iPhone Live Photo の .MOV を同ステム画像にペア付ける。
	// 画像がない単独 MOV は何もせず、従来の QuickTime メタデータで解決される。
	scanner.PairLivePhotos(files)

	// FR-043: 進捗 bar。Progress が nil のときは noop。
	progress := cfg.Progress
	if progress == nil {
		progress = noopProgress{}
	}
	progress.SetTotal(len(files))
	defer progress.Stop()

	summary := Summary{DryRun: cfg.DryRun, Copy: cfg.Copy}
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
			progress.Inc()
		}
	}()

	resolver := mover.NewCollisionResolver()
	pool := NewPool[*scanner.MediaFile](cfg.Jobs, func(ctx context.Context, mf *scanner.MediaFile) {
		resultCh <- processFile(ctx, cfg, resolver, mf)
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
		// エラーは quiet でも出す (FR-039: 不可視失敗を防ぐ)
		output.Errorf("%s: %s\n", name, r.Err)
		return
	}

	if cfg.Quiet {
		// per-file 行を抑止 (FR-039)。ヘッダ・サマリは呼び出し元で出す。
		return
	}

	verboseSuffix := ""
	if cfg.Verbose {
		verboseSuffix = fmt.Sprintf(" [%s]", r.Capture.Source)
	}

	arrow := "==>"
	prefix := ""
	if cfg.DryRun {
		arrow = "->"
		prefix = "[dry-run] "
	}

	switch r.Outcome {
	case OutcomeSkippedDup:
		// FR-027: "IMG_1234.jpg ==> SKIP (duplicate of existing)"
		output.Printf("%s%s %s SKIP (duplicate of existing)%s\n", prefix, name, arrow, verboseSuffix)
	case OutcomeRenamed:
		rel := relativeToTarget(cfg.Target, r.FinalPath)
		output.Printf("%s%s %s %s (renamed: collision)%s\n", prefix, name, arrow, rel, verboseSuffix)
	default: // OutcomeMoved
		rel := r.Slot.RelativePath()
		if r.FinalPath != "" && r.FinalPath != r.Slot.FullPath() {
			rel = relativeToTarget(cfg.Target, r.FinalPath)
		}
		output.Printf("%s%s %s %s%s\n", prefix, name, arrow, rel, verboseSuffix)
	}
}

// relativeToTarget は target 配下のパスを target 相対 (例: "2025/2025-03-14/IMG.jpg") にする。
func relativeToTarget(target, fullPath string) string {
	sep := string(filepath.Separator)
	if strings.HasPrefix(fullPath, target+sep) {
		return fullPath[len(target)+len(sep):]
	}
	return fullPath
}
