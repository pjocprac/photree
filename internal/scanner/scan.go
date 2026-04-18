package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ScanFlat は resolvedSrc の直下にあるエントリを列挙する (非再帰、デフォルト動作)。
//
// FR-002: 直下のみ列挙、サブディレクトリには降下しない。
// FR-003: 名前が "." で始まるエントリはファイル・ディレクトリ問わずスキップ。
//
//	シンボリックリンクは file / dir 問わず辿らない (lstat ベースで判定)。
//
// FR-004: サブディレクトリは無視 (移動も処理もしない)。
//
// 返される []*MediaFile は resolvedSrc 相対で RelativePath を持つ。
// AAE のペアリングはここでは行わない (scanner.PairAAE を別途呼ぶこと)。
func ScanFlat(resolvedSrc string) ([]*MediaFile, error) {
	entries, err := os.ReadDir(resolvedSrc)
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", resolvedSrc, err)
	}

	out := make([]*MediaFile, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue // hidden (FR-003)
		}

		info, err := entry.Info()
		if err != nil {
			// 走査途中でファイルが消えた等。この 1 件は skip し、バッチは続ける。
			continue
		}

		mode := info.Mode()
		if mode&os.ModeSymlink != 0 {
			continue // symlink は辿らない (FR-003)
		}
		if !mode.IsRegular() {
			// ディレクトリ・デバイス・pipe 等は飛ばす (FR-004)
			continue
		}

		mf := newMediaFile(resolvedSrc, name, info)
		out = append(out, mf)
	}
	return out, nil
}

func newMediaFile(root, name string, info os.FileInfo) *MediaFile {
	ext, isAAE := classify(name)
	return &MediaFile{
		SourcePath:   filepath.Join(root, name),
		RelativePath: name,
		Ext:          ext,
		Size:         info.Size(),
		ModTime:      info.ModTime(),
		IsAAE:        isAAE,
	}
}
