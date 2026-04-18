package importer

import (
	"context"
	"fmt"
	"os"

	"github.com/pjocprac/photree/internal/capturedate"
	"github.com/pjocprac/photree/internal/mover"
	"github.com/pjocprac/photree/internal/scanner"
)

// processFile は 1 ファイルを処理して Result を返す。
// 撮影日解決 → 宛先 slot 構築 → (dry-run なら途中で止める) → MkdirAll →
// CollisionResolver → mover.Move または source 削除 (重複) という流れ。
func processFile(ctx context.Context, cfg RunConfig, resolver *mover.CollisionResolver, mf *scanner.MediaFile) Result {
	if ctx.Err() != nil {
		return Result{File: mf, Outcome: OutcomeFailed, Err: ctx.Err()}
	}

	// FR-016/017/018: .AAE にペア画像があれば撮影日を借用 (なければ mtime)。
	// FR-042: Live Photo の .MOV も同ステム画像とペア付けされていれば借用。
	// サイドカー種別に関係なく Pair != nil で borrow 判定する。
	var capRes capturedate.Result
	if mf.Pair != nil {
		capRes = capturedate.Resolve(mf.Pair)
	} else {
		capRes = capturedate.Resolve(mf)
	}
	slot := mover.BuildSlot(cfg.Target, capRes.Time, mf.Name(), cfg.Granularity)

	if cfg.DryRun {
		// FS を変更しない (FR-023, SC-006)。ただし collision 判定 (read-only) は
		// 行うことで正確な予定行を表示する (US4 acceptance)。resolver の予約 map は
		// インメモリ更新だけで済むため FS には影響しない。
		resolution, err := resolver.AllocateName(slot, mf.SourcePath)
		if err != nil {
			return Result{File: mf, Capture: capRes, Slot: slot, Outcome: OutcomeFailed, Err: err}
		}
		switch {
		case resolution.IsDuplicate:
			return Result{File: mf, Capture: capRes, Slot: slot, Outcome: OutcomeSkippedDup, FinalPath: resolution.FinalPath}
		case resolution.FinalName != slot.Filename:
			return Result{File: mf, Capture: capRes, Slot: slot, Outcome: OutcomeRenamed, FinalPath: resolution.FinalPath}
		default:
			return Result{File: mf, Capture: capRes, Slot: slot, Outcome: OutcomeMoved, FinalPath: resolution.FinalPath}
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

	// US3: 衝突・重複解決 (FR-019/020/021/022)。
	resolution, err := resolver.AllocateName(slot, mf.SourcePath)
	if err != nil {
		return Result{
			File:    mf,
			Capture: capRes,
			Slot:    slot,
			Outcome: OutcomeFailed,
			Err:     err,
		}
	}

	if resolution.IsDuplicate {
		// FR-020: 既存と byte-identical → source を削除し、target は不変。
		// FR-040: --copy モードでは source を保持する (削除しない)。
		if !cfg.Copy {
			if err := os.Remove(mf.SourcePath); err != nil {
				return Result{
					File:      mf,
					Capture:   capRes,
					Slot:      slot,
					Outcome:   OutcomeFailed,
					FinalPath: resolution.FinalPath,
					Err:       fmt.Errorf("remove duplicate source %s: %w", mf.SourcePath, err),
				}
			}
		}
		return Result{
			File:      mf,
			Capture:   capRes,
			Slot:      slot,
			Outcome:   OutcomeSkippedDup,
			FinalPath: resolution.FinalPath,
		}
	}

	// Move 先が元の slot.Filename と違う = 衝突 -N リネーム (FR-021)。
	outcome := OutcomeMoved
	if resolution.FinalName != slot.Filename {
		outcome = OutcomeRenamed
	}

	// FR-040: --copy なら source を残して複製。既定は従来通り move。
	var transferErr error
	if cfg.Copy {
		transferErr = mover.Copy(mf.SourcePath, resolution.FinalPath)
	} else {
		transferErr = mover.Move(mf.SourcePath, resolution.FinalPath)
	}
	if transferErr != nil {
		return Result{
			File:      mf,
			Capture:   capRes,
			Slot:      slot,
			Outcome:   OutcomeFailed,
			FinalPath: resolution.FinalPath,
			Err:       transferErr,
		}
	}

	return Result{
		File:      mf,
		Capture:   capRes,
		Slot:      slot,
		Outcome:   outcome,
		FinalPath: resolution.FinalPath,
	}
}
