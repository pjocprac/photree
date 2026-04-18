// Package scanner は source ディレクトリを走査して処理対象ファイルを列挙する。
// 非再帰 (デフォルト) と再帰 (-r フラグ) の両モードを提供する。
package scanner

import (
	"path/filepath"
	"strings"
	"time"
)

// MediaFile は source 側の 1 エントリ。
// scanner が生成し、scanner の pre-scan で Pair を埋めたあとは
// importer/worker 側で read-only として扱う。
type MediaFile struct {
	// SourcePath は source ディレクトリ配下の絶対パス (解決済み)。
	SourcePath string
	// RelativePath は resolvedSrc からの相対パス。非再帰モードでは
	// 基本ファイル名、再帰モードではサブパスを含む。
	RelativePath string
	// Ext は strings.ToLower(filepath.Ext(name)) の結果 (ドット付き、例: ".heic")。
	// FR-008: 拡張子判定は大文字小文字を区別しない。
	Ext string
	// Size は os.Stat の結果 (bytes)。
	Size int64
	// ModTime は os.Stat の mtime。撮影日フォールバック (FR-005 #6) に使う。
	ModTime time.Time
	// IsAAE は Ext == ".aae" を高速判定用にキャッシュしたもの。
	IsAAE bool
	// Pair は .AAE の場合のみ設定される。同じ親ディレクトリ内のペア画像への参照 (FR-016)。
	Pair *MediaFile
}

// Name は SourcePath のファイル名部分を返す (大文字小文字保持)。
// FR-013: 元のファイル名を移動後も保持する。
func (m *MediaFile) Name() string {
	return filepath.Base(m.SourcePath)
}

// Stem は拡張子を除いたファイル名を返す (大文字小文字保持)。
// .AAE ペアリング (FR-016) のキーになる。
func (m *MediaFile) Stem() string {
	name := m.Name()
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// aaeExt は AAE 判定用の小文字拡張子。
const aaeExt = ".aae"

// classify は name から Ext / IsAAE を導出する。
func classify(name string) (ext string, isAAE bool) {
	ext = strings.ToLower(filepath.Ext(name))
	isAAE = ext == aaeExt
	return ext, isAAE
}

// imageExts は Live Photo のペア候補となる画像形式 (FR-042)。
// .mov はここに含めない (MOV 側は borrow する側)。
// RAW (DNG/CR2/CR3/NEF/ARW/RAF/ORF/RW2) と WebP/AVIF も含む: iPhone ProRAW や
// Android の動画と組み合わせたペアリングに対応。
var imageExts = map[string]struct{}{
	".heic": {},
	".heif": {},
	".avif": {},
	".jpg":  {},
	".jpeg": {},
	".png":  {},
	".webp": {},
	".dng":  {},
	".cr2":  {},
	".cr3":  {},
	".nef":  {},
	".arw":  {},
	".raf":  {},
	".orf":  {},
	".rw2":  {},
}

func isImageExt(ext string) bool {
	_, ok := imageExts[ext]
	return ok
}
