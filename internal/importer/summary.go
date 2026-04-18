// Package importer は scanner が集めた MediaFile 群をパイプラインで処理し、
// 並列移動・衝突解決・エラー集約を行う。
package importer

import "fmt"

// Summary は取り込み実行の集計結果。
// FR-027 のサマリ行、FR-028 の dry-run サマリ、FR-034 の中断サマリ、
// FR-040 の copy モードでの動詞切替をここで組み立てる。
type Summary struct {
	Moved       int  // OutcomeMoved + OutcomeRenamed の合計
	SkippedDup  int  // OutcomeSkippedDup の件数
	Failed      int  // OutcomeFailed の件数
	Interrupted bool // SIGINT グレースフル終了 (FR-034)
	DryRun      bool // dry-run モードの集計かどうか (FR-028)
	Copy        bool // copy モードかどうか。動詞を "copied" に切替 (FR-040)
}

// FormatLine はサマリの最終行を返す (末尾改行なし)。
// 通常 move:        "42 photos/movies imported (3 skipped as duplicates)"
// 中断時:          "[interrupted] 42 photos/movies imported (3 skipped as duplicates)"
// dry-run move:    "[dry-run] 42 photos/movies would be imported (3 would be skipped as duplicates)"
// copy:            "42 photos/movies copied (3 skipped as duplicates)"
// dry-run copy:    "[dry-run] 42 photos/movies would be copied (3 would be skipped as duplicates)"
func (s Summary) FormatLine() string {
	prefix := ""
	if s.DryRun {
		prefix += "[dry-run] "
	}
	if s.Interrupted {
		prefix += "[interrupted] "
	}

	verb := "imported"
	verbWould := "would be imported"
	if s.Copy {
		verb = "copied"
		verbWould = "would be copied"
	}

	if s.DryRun {
		return fmt.Sprintf("%s%d photos/movies %s (%d would be skipped as duplicates)",
			prefix, s.Moved, verbWould, s.SkippedDup)
	}
	return fmt.Sprintf("%s%d photos/movies %s (%d skipped as duplicates)",
		prefix, s.Moved, verb, s.SkippedDup)
}
