package scanner

import (
	"path/filepath"
	"strings"
)

// PairLivePhotos は iPhone Live Photo の `.MOV` を同じステムの画像 (HEIC/HEIF/JPG/PNG 等) に
// ペア付ける (FR-042)。PairAAE と同じく MediaFile.Pair に参照を設定するので、
// 下流の worker は `mf.Pair != nil` だけで borrow 判定できる。
//
// 動作:
//   - `.mov` のうち同じ親ディレクトリ内に同一ステムの画像があるものは、その画像を Pair に設定
//   - 画像が見つからない単独 MOV (通常動画) は何もしない → 従来通り QuickTime メタデータで独立解決
//   - 再帰モード時もペアは同一親ディレクトリに限定 (FR-016 と同じ localness)
//   - 同じステムの画像が複数存在する場合 (例: `.HEIC` と `.jpg`) は走査で先に見つかったものを採用
func PairLivePhotos(files []*MediaFile) {
	type key struct{ dir, stem string }
	imageByKey := make(map[key]*MediaFile, len(files))

	for _, mf := range files {
		if !isImageExt(mf.Ext) {
			continue
		}
		k := key{
			dir:  filepath.Dir(mf.SourcePath),
			stem: strings.ToLower(mf.Stem()),
		}
		if _, exists := imageByKey[k]; !exists {
			imageByKey[k] = mf
		}
	}

	for _, mf := range files {
		// Live Photo 候補は .mov のみ (`.m4v` は通常動画フォーマットとして除外)。
		if mf.Ext != ".mov" {
			continue
		}
		// 既に Pair が設定されている (理論上ここでは起こらないが念のため) のは飛ばす。
		if mf.Pair != nil {
			continue
		}
		k := key{
			dir:  filepath.Dir(mf.SourcePath),
			stem: strings.ToLower(mf.Stem()),
		}
		if pair, ok := imageByKey[k]; ok {
			mf.Pair = pair
		}
	}
}
