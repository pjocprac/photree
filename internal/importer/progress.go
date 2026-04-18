package importer

// Progress は取り込み中の件数進捗を受け取るインタフェース (FR-043)。
// main.go が cli.ProgressBar を渡して初期化し、pipeline.Run は全件数確定後の
// SetTotal、結果受信ごとの Inc、終了時の Stop を呼ぶ。
//
// cli ↔ importer の循環依存を避けるために interface 化している (cli.ProgressBar
// は実装、importer は抽象のみ参照)。
type Progress interface {
	SetTotal(total int)
	Inc()
	Stop()
}

// noopProgress は Progress を要求するが実体を渡されなかった場合のデフォルト実装。
type noopProgress struct{}

func (noopProgress) SetTotal(int) {}
func (noopProgress) Inc()         {}
func (noopProgress) Stop()        {}
