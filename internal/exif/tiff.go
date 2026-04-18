// Package exif は TIFF ヘッダ + IFD 走査による最小限の EXIF リーダを提供する。
// FR-007 の JPEG / HEIC / PNG いずれのパーサからも共通で使う。
// 対応タグは DateTimeOriginal(0x9003), CreateDate(0x9004),
// SubSecTimeOriginal(0x9291), OffsetTimeOriginal(0x9011) のみ。
package exif

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	ErrNotTIFF      = errors.New("not a TIFF stream")
	ErrMalformedIFD = errors.New("malformed IFD")
	ErrNoExifIFD    = errors.New("no Exif SubIFD")
)

// 異常な entry count を弾く閾値。TIFF spec 上は制約なしだが、
// DateTime 系タグを探すだけなので数百件あれば十分。
const maxIFDEntries = 512

// IFD0 内の Exif SubIFD を指すポインタタグ。
const tagExifIFDPointer uint16 = 0x8769

// Entry は IFD 内の 1 タグ。Raw は type * count バイトの値 (4 バイト以下なら
// entry 本体から、超えるなら外部オフセット参照から読んだもの)。
type Entry struct {
	ID    uint16
	Type  uint16
	Count uint32
	Raw   []byte
}

// TIFF はヘッダを検証した TIFF ブロックのラッパ。
// data は呼び出し側が生存させ続ける前提で内部参照する (コピーしない)。
type TIFF struct {
	data    []byte
	order   binary.ByteOrder
	ifd0Off uint32
}

// Parse は先頭が TIFF ヘッダ (II / MM + 0x002A + IFD0 オフセット) であることを検証する。
func Parse(data []byte) (*TIFF, error) {
	if len(data) < 8 {
		return nil, ErrNotTIFF
	}
	var order binary.ByteOrder
	switch {
	case data[0] == 'I' && data[1] == 'I':
		order = binary.LittleEndian
	case data[0] == 'M' && data[1] == 'M':
		order = binary.BigEndian
	default:
		return nil, ErrNotTIFF
	}
	if order.Uint16(data[2:4]) != 0x002A {
		return nil, ErrNotTIFF
	}
	off := order.Uint32(data[4:8])
	if int(off) >= len(data) {
		return nil, ErrMalformedIFD
	}
	return &TIFF{data: data, order: order, ifd0Off: off}, nil
}

// Order は検出したバイトオーダーを返す。
func (t *TIFF) Order() binary.ByteOrder { return t.order }

// ReadIFD はオフセット位置の IFD を読む。
// entries は tag id → Entry のマップ、next は次 IFD へのオフセット (0 なら末尾)。
func (t *TIFF) ReadIFD(offset uint32) (entries map[uint16]Entry, next uint32, err error) {
	if int(offset)+2 > len(t.data) {
		return nil, 0, ErrMalformedIFD
	}
	count := t.order.Uint16(t.data[offset : offset+2])
	if count > maxIFDEntries {
		return nil, 0, fmt.Errorf("%w: entry count %d exceeds %d", ErrMalformedIFD, count, maxIFDEntries)
	}
	entries = make(map[uint16]Entry, count)
	base := int(offset) + 2
	if base+int(count)*12 > len(t.data) {
		return nil, 0, ErrMalformedIFD
	}
	for i := 0; i < int(count); i++ {
		eo := base + i*12
		id := t.order.Uint16(t.data[eo : eo+2])
		typ := t.order.Uint16(t.data[eo+2 : eo+4])
		cnt := t.order.Uint32(t.data[eo+4 : eo+8])
		ts := typeSize(typ)
		if ts == 0 {
			// 未知タイプは skip (要件タグだけ取り出せれば良い)
			continue
		}
		size := int(cnt) * ts
		var raw []byte
		if size <= 4 {
			raw = append([]byte(nil), t.data[eo+8:eo+8+size]...)
		} else {
			valOff := t.order.Uint32(t.data[eo+8 : eo+12])
			if int(valOff)+size > len(t.data) {
				// 不正な値オフセット: そのタグは skip
				continue
			}
			raw = append([]byte(nil), t.data[valOff:int(valOff)+size]...)
		}
		entries[id] = Entry{ID: id, Type: typ, Count: cnt, Raw: raw}
	}
	nextOff := base + int(count)*12
	if nextOff+4 > len(t.data) {
		return entries, 0, nil
	}
	next = t.order.Uint32(t.data[nextOff : nextOff+4])
	return entries, next, nil
}

// IFD0 は最初の IFD を読む。
func (t *TIFF) IFD0() (map[uint16]Entry, error) {
	entries, _, err := t.ReadIFD(t.ifd0Off)
	return entries, err
}

// ExifIFD は IFD0 の 0x8769 (Exif SubIFD pointer) を解決して Exif IFD を読む。
// ポインタがなければ ErrNoExifIFD。
func (t *TIFF) ExifIFD() (map[uint16]Entry, error) {
	ifd0, err := t.IFD0()
	if err != nil {
		return nil, err
	}
	e, ok := ifd0[tagExifIFDPointer]
	if !ok {
		return nil, ErrNoExifIFD
	}
	if e.Type != 4 || e.Count != 1 || len(e.Raw) != 4 {
		return nil, fmt.Errorf("%w: Exif IFD pointer tag malformed (type=%d count=%d)", ErrMalformedIFD, e.Type, e.Count)
	}
	off := t.order.Uint32(e.Raw)
	entries, _, err := t.ReadIFD(off)
	return entries, err
}

// typeSize は TIFF field type の 1 要素あたりのバイト数を返す。
// 未知 type は 0。
func typeSize(t uint16) int {
	switch t {
	case 1, 2, 7: // BYTE, ASCII, UNDEFINED
		return 1
	case 3: // SHORT
		return 2
	case 4, 9: // LONG, SLONG
		return 4
	case 5, 10: // RATIONAL, SRATIONAL
		return 8
	default:
		return 0
	}
}
