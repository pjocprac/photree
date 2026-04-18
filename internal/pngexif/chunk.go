// Package pngexif は PNG の eXIf チャンクを抽出する (PNG 1.3 拡張)。
// 存在しなければ ErrNoExif。
package pngexif

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// MaxScanBytes は metadata 抽出のために読む最大バイト数 (FR-009)。
const MaxScanBytes = 512 * 1024

var (
	ErrNotPNG = errors.New("not a PNG stream")
	ErrNoExif = errors.New("no eXIf chunk found")
)

var pngSignature = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}

// ExtractEXIF は PNG ストリームから eXIf チャンクのデータ (TIFF バイト列) を返す。
// CRC は検証しない (壊れていても mtime フォールバックで十分)。
func ExtractEXIF(r io.Reader) ([]byte, error) {
	lr := io.LimitReader(r, MaxScanBytes)

	sig := make([]byte, 8)
	if _, err := io.ReadFull(lr, sig); err != nil {
		return nil, ErrNotPNG
	}
	if !bytes.Equal(sig, pngSignature) {
		return nil, ErrNotPNG
	}

	for {
		var hdr [8]byte
		if _, err := io.ReadFull(lr, hdr[:]); err != nil {
			return nil, ErrNoExif
		}
		length := binary.BigEndian.Uint32(hdr[0:4])
		typ := string(hdr[4:8])

		if typ == "IEND" {
			return nil, ErrNoExif
		}
		if typ == "eXIf" {
			data := make([]byte, length)
			if _, err := io.ReadFull(lr, data); err != nil {
				return nil, ErrNoExif
			}
			// skip CRC (4 bytes)
			if _, err := io.CopyN(io.Discard, lr, 4); err != nil {
				return nil, ErrNoExif
			}
			return data, nil
		}
		// skip data + CRC
		if _, err := io.CopyN(io.Discard, lr, int64(length)+4); err != nil {
			return nil, ErrNoExif
		}
	}
}
