package scanner

import (
	"path/filepath"
	"strings"
)

// PairAAE は files をその場で更新し、.AAE エントリに同じ親ディレクトリ内の
// ペア画像/動画への参照 (MediaFile.Pair) を設定する。
//
// FR-016: ステム部のマッチは大文字小文字区別なし。同じ親ディレクトリ内のみで
// 照合する (再帰モード時も親ディレクトリをまたがない)。
// FR-017: ペアが見つからない .AAE は Pair==nil のまま残し、呼び出し側で自身の
// mtime フォールバックを選ぶ。
//
// FR-033(b) 等で走査から除外されたファイルは files に含まれないので、
// ここではそれらのペアリングも発生しない (自然に守られる)。
func PairAAE(files []*MediaFile) {
	// 親ディレクトリごとに「小文字ステム → 非 AAE の MediaFile」の索引を作る。
	// 同じステムで拡張子違いの画像が複数ある場合は最初に出現したものを採用する
	// (FR の Edge Case: ペア候補が複数 → 最初に解決された画像を採用)。
	type key struct{ dir, stem string }
	index := make(map[key]*MediaFile, len(files))

	for _, mf := range files {
		if mf.IsAAE {
			continue
		}
		k := key{
			dir:  filepath.Dir(mf.SourcePath),
			stem: strings.ToLower(mf.Stem()),
		}
		if _, exists := index[k]; !exists {
			index[k] = mf
		}
	}

	for _, mf := range files {
		if !mf.IsAAE {
			continue
		}
		k := key{
			dir:  filepath.Dir(mf.SourcePath),
			stem: strings.ToLower(mf.Stem()),
		}
		if pair, ok := index[k]; ok {
			mf.Pair = pair
		}
	}
}
