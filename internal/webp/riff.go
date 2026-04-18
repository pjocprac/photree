// Package webp は WebP (RIFF コンテナ) の `EXIF` チャンクから TIFF バイト列を取り出す。
// 撮影日時抽出用。FR-045。
package webp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// MaxScanBytes は metadata 抽出のためにスキャンする最大バイト数 (FR-009)。
const MaxScanBytes = 512 * 1024

var (
	ErrNotWebP = errors.New("not a WebP stream")
	ErrNoExif  = errors.New("no EXIF chunk found")
)

// ExtractEXIF は WebP RIFF コンテナから EXIF チャンクの中身 (TIFF ブロック) を返す。
//
// レイアウト:
//
//	0..3:  "RIFF"
//	4..7:  file_size (little-endian uint32、ヘッダの残り = file_size - 4)
//	8..11: "WEBP"
//	12..:  各チャンク (4 バイトの FourCC + little-endian uint32 size + data + pad)
//	       奇数サイズの場合 1 バイトのパディングが付く。
//
// CRC 検証は行わない (他フォーマットと揃えて最小限の正当性チェックのみ)。
func ExtractEXIF(r io.Reader) ([]byte, error) {
	lr := io.LimitReader(r, MaxScanBytes)

	var header [12]byte
	if _, err := io.ReadFull(lr, header[:]); err != nil {
		return nil, ErrNotWebP
	}
	if !bytes.Equal(header[0:4], []byte("RIFF")) || !bytes.Equal(header[8:12], []byte("WEBP")) {
		return nil, ErrNotWebP
	}

	for {
		var chunkHeader [8]byte
		if _, err := io.ReadFull(lr, chunkHeader[:]); err != nil {
			return nil, ErrNoExif
		}
		chunkType := string(chunkHeader[0:4])
		chunkSize := binary.LittleEndian.Uint32(chunkHeader[4:8])

		if chunkType == "EXIF" {
			data := make([]byte, chunkSize)
			if _, err := io.ReadFull(lr, data); err != nil {
				return nil, ErrNoExif
			}
			return data, nil
		}
		// skip chunk body + pad (奇数サイズなら 1 バイト pad)
		skip := int64(chunkSize)
		if chunkSize%2 == 1 {
			skip++
		}
		if _, err := io.CopyN(io.Discard, lr, skip); err != nil {
			return nil, ErrNoExif
		}
	}
}
