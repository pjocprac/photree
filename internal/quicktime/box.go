// Package quicktime は MP4/MOV (QuickTime/ISO BMFF) ファイルから
// 撮影日時 (moov/mvhd, moov/meta/ilst/©day) を抽出する。
package quicktime

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
)

// MaxScanBytes は moov を探すために読むバッファ量 (FR-009)。
// 先頭で見つからない場合は末尾も同量だけ読む。
const MaxScanBytes = 512 * 1024

var (
	ErrNoMoov    = errors.New("no moov atom found")
	ErrMalformed = errors.New("malformed QuickTime stream")
)

type boxHeader struct {
	Size    uint64
	Type    [4]byte
	HdrSize int
}

func readBoxHeader(data []byte, pos int) (h boxHeader, next int, err error) {
	if pos+8 > len(data) {
		return h, 0, io.ErrUnexpectedEOF
	}
	size32 := binary.BigEndian.Uint32(data[pos : pos+4])
	copy(h.Type[:], data[pos+4:pos+8])
	h.HdrSize = 8
	switch size32 {
	case 1:
		if pos+16 > len(data) {
			return h, 0, io.ErrUnexpectedEOF
		}
		h.Size = binary.BigEndian.Uint64(data[pos+8 : pos+16])
		h.HdrSize = 16
	case 0:
		h.Size = uint64(len(data) - pos)
	default:
		h.Size = uint64(size32)
	}
	if h.Size < uint64(h.HdrSize) {
		return h, 0, ErrMalformed
	}
	end := pos + int(h.Size)
	if end > len(data) {
		end = len(data)
	}
	return h, end, nil
}

// findChild は parent body の直下から名前一致する box を探してボディ部を返す。
func findChild(parent []byte, name string) ([]byte, bool) {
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

// locateMoov は buf 内から moov ボックスのボディを探す。
// 成功時は moov のボディを返す。
// まず box-walk を試し、失敗したら substring 検索 (tail-only 読みのとき用)。
func locateMoov(buf []byte) ([]byte, bool) {
	// box walk
	pos := 0
	for pos < len(buf) {
		h, next, err := readBoxHeader(buf, pos)
		if err != nil {
			break
		}
		if string(h.Type[:]) == "moov" {
			bodyStart := pos + h.HdrSize
			if bodyStart > len(buf) || next > len(buf) {
				return nil, false
			}
			return buf[bodyStart:next], true
		}
		pos = next
	}
	// substring 検索: buf の途中から box 境界を探る (末尾読みの場合)。
	for i := 4; i+8 <= len(buf); i++ {
		if buf[i] == 'm' && buf[i+1] == 'o' && buf[i+2] == 'o' && buf[i+3] == 'v' {
			boxStart := i - 4
			if boxStart < 0 {
				continue
			}
			size32 := binary.BigEndian.Uint32(buf[boxStart : boxStart+4])
			if size32 < 8 || int(boxStart)+int(size32) > len(buf) {
				continue
			}
			return buf[boxStart+8 : boxStart+int(size32)], true
		}
	}
	return nil, false
}

// readMoov はファイルから moov のボディだけを取り出す。
// 先頭 MaxScanBytes で見つからなければ末尾 MaxScanBytes も試す。
func readMoov(f *os.File, fileSize int64) ([]byte, error) {
	head, err := readPrefix(f, 0, MaxScanBytes, fileSize)
	if err != nil {
		return nil, err
	}
	if moov, ok := locateMoov(head); ok {
		return moov, nil
	}
	if fileSize > MaxScanBytes {
		tailStart := fileSize - MaxScanBytes
		tail, err := readPrefix(f, tailStart, MaxScanBytes, fileSize)
		if err != nil {
			return nil, err
		}
		if moov, ok := locateMoov(tail); ok {
			return moov, nil
		}
	}
	return nil, ErrNoMoov
}

func readPrefix(f *os.File, off, size, fileSize int64) ([]byte, error) {
	if off < 0 {
		off = 0
	}
	if off >= fileSize {
		return nil, nil
	}
	if off+size > fileSize {
		size = fileSize - off
	}
	buf := make([]byte, size)
	n, err := f.ReadAt(buf, off)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return buf[:n], nil
}
