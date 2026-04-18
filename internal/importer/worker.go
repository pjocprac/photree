package importer

import (
	"context"
	"fmt"
	"os"

	"github.com/pjocprac/photree/internal/capturedate"
	"github.com/pjocprac/photree/internal/mover"
	"github.com/pjocprac/photree/internal/scanner"
)

// processFile は 1 ファイルを処理して Result を返す (US1 版)。
// US3 で collision / dup 検出を、US4 で dry-run 分岐を、US2 で AAE ペアリングを追加する予定。
func processFile(ctx context.Context, cfg RunConfig, mf *scanner.MediaFile) Result {
	if ctx.Err() != nil {
		return Result{File: mf, Outcome: OutcomeFailed, Err: ctx.Err()}
	}

	capRes := capturedate.Resolve(mf)
	slot := mover.BuildSlot(cfg.Target, capRes.Time, mf.Name())

	if cfg.DryRun {
		// US4 で詳細化。US1 段階では dry-run でも collision 判定はしない。
		return Result{
			File:      mf,
			Capture:   capRes,
			Slot:      slot,
			Outcome:   OutcomeMoved,
			FinalPath: slot.FullPath(),
		}
	}

	if err := os.MkdirAll(slot.DirPath(), 0755); err != nil {
		return Result{
			File:    mf,
			Capture: capRes,
			Slot:    slot,
			Outcome: OutcomeFailed,
			Err:     fmt.Errorf("mkdir %s: %w", slot.DirPath(), err),
		}
	}

	// US1 では衝突は単純にエラーで扱う (US3 で byte-identity 判定と -N リネームに置き換え)。
	if _, err := os.Stat(slot.FullPath()); err == nil {
		return Result{
			File:      mf,
			Capture:   capRes,
			Slot:      slot,
			Outcome:   OutcomeFailed,
			FinalPath: slot.FullPath(),
			Err:       fmt.Errorf("destination already exists: %s", slot.FullPath()),
		}
	}

	if err := mover.Move(mf.SourcePath, slot.FullPath()); err != nil {
		return Result{
			File:    mf,
			Capture: capRes,
			Slot:    slot,
			Outcome: OutcomeFailed,
			Err:     err,
		}
	}

	return Result{
		File:      mf,
		Capture:   capRes,
		Slot:      slot,
		Outcome:   OutcomeMoved,
		FinalPath: slot.FullPath(),
	}
}
