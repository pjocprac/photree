// Package importer は scanner が集めた MediaFile 群をパイプラインで処理し、
// 並列移動・衝突解決・エラー集約を行う。
package importer

import "fmt"

// Summary は取り込み実行の集計結果。
// FR-027 のサマリ行、FR-028 の dry-run サマリ、FR-034 の中断サマリを組み立てるのに使う。
type Summary struct {
	// Moved は通常移動 + リネーム付き移動 (Outcome: Moved or Renamed) の合計。
	Moved int
	// SkippedDup は byte-identical 重複として source 側を削除した件数 (Outcome: SkippedDup)。
	SkippedDup int
	// Failed はエラーで処理できなかった件数 (Outcome: Failed)。
	Failed int
	// Interrupted は SIGINT でグレースフル終了した場合に true (FR-034)。
	Interrupted bool
	// DryRun は dry-run モードで計算されたサマリかどうか (FR-028 用)。
	DryRun bool
}

// FormatLine はサマリの最終行を返す (末尾改行なし)。
// 通常モード:   "42 photos/movies imported (3 skipped as duplicates)"
// 中断時:       "[interrupted] 42 photos/movies imported (3 skipped as duplicates)"
// dry-run:      "[dry-run] 42 photos/movies would be imported (3 would be skipped as duplicates)"
// dry-run中断:  "[dry-run][interrupted] ..."
func (s Summary) FormatLine() string {
	prefix := ""
	if s.DryRun {
		prefix += "[dry-run] "
	}
	if s.Interrupted {
		prefix += "[interrupted] "
	}

	if s.DryRun {
		return fmt.Sprintf("%s%d photos/movies would be imported (%d would be skipped as duplicates)",
			prefix, s.Moved, s.SkippedDup)
	}
	return fmt.Sprintf("%s%d photos/movies imported (%d skipped as duplicates)",
		prefix, s.Moved, s.SkippedDup)
}
