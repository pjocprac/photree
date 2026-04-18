package importer

import (
	"github.com/pjocprac/photree/internal/capturedate"
	"github.com/pjocprac/photree/internal/mover"
	"github.com/pjocprac/photree/internal/scanner"
)

// Outcome は 1 ファイルの処理結果の分類 (data-model.md §4)。
type Outcome int

const (
	OutcomeMoved      Outcome = iota + 1 // 通常移動
	OutcomeRenamed                        // 衝突リネーム付き移動 (US3 で利用)
	OutcomeSkippedDup                     // byte-identical 重複として source 削除 (US3 で利用)
	OutcomeFailed                         // エラー
)

// Result は 1 ファイルの処理結果。
type Result struct {
	File    *scanner.MediaFile
	Capture capturedate.Result
	Slot    mover.DestinationSlot
	Outcome Outcome
	// FinalPath は実際にファイルが置かれたフルパス (絶対)。衝突リネーム時は -N 付き。
	FinalPath string
	Err       error
}
