package scanner

import (
	"fmt"
	"io/fs"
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

// ScanRecursive は resolvedSrc 以下を無制限深度で走査する (`-r` 時)。
//
// FR-033 に従って以下を除外:
//   (a) 名前が "." で始まるエントリ (ファイル・ディレクトリ)
//   (b) macOS パッケージディレクトリ (IsPackageDir)
//   (c) シンボリックリンク (ファイル・ディレクトリ)
//   (d) resolvedDst が resolvedSrc の子孫の場合、その target サブツリー
//       (source ⊇ target のサイクル回避)
//
// RelativePath は resolvedSrc 相対 (サブディレクトリ込み) を格納する。
func ScanRecursive(resolvedSrc, resolvedDst string) ([]*MediaFile, error) {
	var out []*MediaFile

	err := filepath.WalkDir(resolvedSrc, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// 走査中の I/O エラー: そのエントリだけ skip
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		// ルート自体は除外判定に含めない
		if path == resolvedSrc {
			return nil
		}

		name := d.Name()
		// (a) dot-prefix skip
		if strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}
		mode := info.Mode()
		// (c) symlink は file/dir 問わず辿らない
		if mode&os.ModeSymlink != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			// (b) macOS パッケージ除外
			if IsPackageDir(name) {
				return fs.SkipDir
			}
			// (d) target サブツリー除外 (source ⊇ target サイクル回避)
			if resolvedDst != "" && path == resolvedDst {
				return fs.SkipDir
			}
			return nil
		}

		if !mode.IsRegular() {
			return nil
		}

		rel, err := filepath.Rel(resolvedSrc, path)
		if err != nil {
			rel = name
		}
		ext, isAAE := classify(name)
		out = append(out, &MediaFile{
			SourcePath:   path,
			RelativePath: rel,
			Ext:          ext,
			Size:         info.Size(),
			ModTime:      info.ModTime(),
			IsAAE:        isAAE,
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", resolvedSrc, err)
	}
	return out, nil
}
