package scanner

import "strings"

// packageDirSuffixes は再帰モードで descend しない macOS パッケージ拡張子の一覧。
// FR-033(b): `.photoslibrary`, `.app`, `.bundle`, `.framework`, `.aplibrary`, `.pkg`。
var packageDirSuffixes = []string{
	".photoslibrary",
	".app",
	".bundle",
	".framework",
	".aplibrary",
	".pkg",
}

// IsPackageDir は name が macOS のパッケージディレクトリ相当かを返す。
// 大文字小文字は区別しない。
func IsPackageDir(name string) bool {
	lower := strings.ToLower(name)
	for _, suf := range packageDirSuffixes {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return false
}
