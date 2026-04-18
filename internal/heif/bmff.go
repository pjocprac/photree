// Package heif は HEIC/HEIF (ISO BMFF) ファイルから Exif item を抽出する。
// 対応する box: ftyp, meta, iinf, infe, iloc。
package heif

import (
	"encoding/binary"
	"errors"
	"io"
)

// MaxScanBytes は metadata 抽出のためにバッファに取り込む最大バイト数 (FR-009)。
const MaxScanBytes = 512 * 1024

var (
	ErrNotBMFF = errors.New("not ISO BMFF")
	ErrNoExif  = errors.New("no Exif item found")
)

// boxHeader は size/type/headerSize を保持する box ヘッダ。
type boxHeader struct {
	// Size は box 全体のサイズ (ヘッダ込み)。0 ならファイル末尾まで。
	Size uint64
	Type [4]byte
	// HdrSize は 8 または 16 (64bit size 表現時)。
	HdrSize int
}

// readBoxHeader は data[pos:] の先頭にある box ヘッダを読む。
// next は次 box の開始位置 (pos + total size)。
func readBoxHeader(data []byte, pos int) (h boxHeader, next int, err error) {
	if pos+8 > len(data) {
		return h, 0, io.ErrUnexpectedEOF
	}
	size32 := binary.BigEndian.Uint32(data[pos : pos+4])
	copy(h.Type[:], data[pos+4:pos+8])
	h.HdrSize = 8
	switch size32 {
	case 1:
		// 64bit extended size follows
		if pos+16 > len(data) {
			return h, 0, io.ErrUnexpectedEOF
		}
		h.Size = binary.BigEndian.Uint64(data[pos+8 : pos+16])
		h.HdrSize = 16
	case 0:
		// box extends to EOF
		h.Size = uint64(len(data) - pos)
	default:
		h.Size = uint64(size32)
	}
	if h.Size < uint64(h.HdrSize) {
		return h, 0, errors.New("box size smaller than header")
	}
	end := pos + int(h.Size)
	if end > len(data) {
		end = len(data)
	}
	return h, end, nil
}

// findChildBox は parent body の中から type 名が name と一致する box のボディ部分を返す。
// parent は box ボディ (ヘッダを含まない) を渡す。
func findChildBox(parent []byte, name string) ([]byte, bool) {
	pos := 0
	for pos < len(parent) {
		h, next, err := readBoxHeader(parent, pos)
		if err != nil {
			return nil, false
		}
		if string(h.Type[:]) == name {
			bodyStart := pos + h.HdrSize
			if bodyStart > len(parent) || next > len(parent) {
				return nil, false
			}
			return parent[bodyStart:next], true
		}
		pos = next
	}
	return nil, false
}
