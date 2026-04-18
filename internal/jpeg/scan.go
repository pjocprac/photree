// Package jpeg は JPEG ストリーム先頭の APP1 セグメントをスキャンし、
// 中に含まれる Exif TIFF ブロックを取り出す。
// FR-007: .jpg/.jpeg、FR-009: 読み込み上限あり。
package jpeg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// MaxScanBytes は metadata 抽出のためにスキャンする最大バイト数 (FR-009)。
const MaxScanBytes = 512 * 1024

var (
	ErrNotJPEG   = errors.New("not a JPEG stream")
	ErrNoExif    = errors.New("no APP1 Exif segment found")
	ErrTruncated = errors.New("truncated JPEG segment")
)

const (
	markerSOS  = 0xFFDA
	markerEOI  = 0xFFD9
	markerAPP1 = 0xFFE1
)

// ExtractEXIF は JPEG の SOI を検証し、APP1 "Exif\0\0" を探して TIFF ブロックを返す。
// 実際の画像データ (SOS 以降) は読まない。
func ExtractEXIF(r io.Reader) ([]byte, error) {
	br := &boundedReader{r: r, limit: MaxScanBytes}

	// SOI: 0xFF 0xD8
	var soi [2]byte
	if _, err := io.ReadFull(br, soi[:]); err != nil {
		return nil, ErrNotJPEG
	}
	if soi[0] != 0xFF || soi[1] != 0xD8 {
		return nil, ErrNotJPEG
	}

	for {
		marker, err := readMarker(br)
		if err != nil {
			return nil, ErrNoExif
		}
		if marker == markerSOS || marker == markerEOI {
			// 画像データ到達 / ファイル末尾 → EXIF なし
			return nil, ErrNoExif
		}
		// RST (0xFFD0..0xFFD7), TEM (0xFF01) は length 無し
		if marker >= 0xFFD0 && marker <= 0xFFD7 {
			continue
		}
		var lenBuf [2]byte
		if _, err := io.ReadFull(br, lenBuf[:]); err != nil {
			return nil, ErrTruncated
		}
		segLen := int(binary.BigEndian.Uint16(lenBuf[:]))
		if segLen < 2 {
			return nil, ErrTruncated
		}
		payload := make([]byte, segLen-2)
		if _, err := io.ReadFull(br, payload); err != nil {
			return nil, ErrTruncated
		}
		if marker == markerAPP1 {
			if len(payload) >= 6 && bytes.Equal(payload[:6], []byte("Exif\x00\x00")) {
				return payload[6:], nil
			}
			// XMP 等の別 APP1 はスルー
		}
	}
}

// readMarker は次の JPEG マーカーを読む。
// 入力カーソルは payload 終端の次にあり、そこから 0xFF + 0xFF* + <marker byte> を探す。
func readMarker(r io.Reader) (uint16, error) {
	var b [1]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	if b[0] != 0xFF {
		return 0, errors.New("expected 0xFF marker prefix")
	}
	// 0xFF 連続 (filler) を飛ばして最初の非 0xFF が marker 本体。
	for {
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, err
		}
		if b[0] != 0xFF {
			break
		}
	}
	if b[0] == 0x00 {
		return 0, errors.New("unexpected 0x00 after 0xFF outside segment body")
	}
	return 0xFF00 | uint16(b[0]), nil
}

// boundedReader は上限バイト数以上を読まない wrapper。
type boundedReader struct {
	r     io.Reader
	read  int
	limit int
}

func (b *boundedReader) Read(p []byte) (int, error) {
	if b.read >= b.limit {
		return 0, io.EOF
	}
	remaining := b.limit - b.read
	if len(p) > remaining {
		p = p[:remaining]
	}
	n, err := b.r.Read(p)
	b.read += n
	return n, err
}
