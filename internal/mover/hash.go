package mover

import (
	"crypto/sha256"
	"errors"
	"io"
	"os"
)

// AreIdentical は 2 ファイルの内容が byte-identical かを返す。
// FR-019: 暗号学的ハッシュ (SHA-256) または equivalent バイト単位比較。
// 実装はサイズ短絡 + SHA-256 ストリーミング (research.md §7)。
//   - サイズが違えば即 false (I/O なし)
//   - 同じサイズなら両方を並行ストリームして SHA-256 を比較
func AreIdentical(pathA, pathB string) (bool, error) {
	sa, err := os.Stat(pathA)
	if err != nil {
		return false, err
	}
	sb, err := os.Stat(pathB)
	if err != nil {
		return false, err
	}
	if sa.Size() != sb.Size() {
		return false, nil
	}

	ha, err := sha256File(pathA)
	if err != nil {
		return false, err
	}
	hb, err := sha256File(pathB)
	if err != nil {
		return false, err
	}
	return bytesEqual(ha, hb), nil
}

func sha256File(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return h.Sum(nil), nil
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
