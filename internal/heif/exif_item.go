package heif

import (
	"encoding/binary"
)

// ExtractEXIF は HEIF バイト列 (先頭 MaxScanBytes を読んだもの) から EXIF TIFF ブロックを返す。
// 呼び出し規約:
//   - data は先頭から連続した生ファイルバイト (0 オフセットの ftyp 込み)。
//   - iloc が指す offset/length が data の範囲を超えていたら ErrNoExif (部分読み失敗)。
func ExtractEXIF(data []byte) ([]byte, error) {
	// 先頭は ftyp
	ftypH, ftypEnd, err := readBoxHeader(data, 0)
	if err != nil {
		return nil, ErrNotBMFF
	}
	if string(ftypH.Type[:]) != "ftyp" {
		return nil, ErrNotBMFF
	}

	// top-level で meta を探す
	metaStart := -1
	metaEnd := -1
	pos := ftypEnd
	for pos < len(data) {
		h, next, err := readBoxHeader(data, pos)
		if err != nil {
			break
		}
		if string(h.Type[:]) == "meta" {
			metaStart = pos + h.HdrSize
			metaEnd = next
			break
		}
		pos = next
	}
	if metaStart < 0 {
		return nil, ErrNoExif
	}

	// meta は FullBox (ISO BMFF / HEIF では version+flags あり)
	// QuickTime の meta は FullBox でないがここでは HEIF 専用なので FullBox 前提
	if metaStart+4 > metaEnd {
		return nil, ErrNoExif
	}
	metaBody := data[metaStart+4 : metaEnd]

	iinfBody, ok := findChildBox(metaBody, "iinf")
	if !ok {
		return nil, ErrNoExif
	}
	ilocBody, ok := findChildBox(metaBody, "iloc")
	if !ok {
		return nil, ErrNoExif
	}

	exifItemID, ok := findExifItemID(iinfBody)
	if !ok {
		return nil, ErrNoExif
	}

	extent, ok := findIlocExtent(ilocBody, exifItemID)
	if !ok {
		return nil, ErrNoExif
	}

	end := extent.offset + extent.length
	if end > uint64(len(data)) {
		// 対象範囲がバッファの外。先頭 MaxScanBytes しか持っていない場合あり得る。
		return nil, ErrNoExif
	}
	raw := data[extent.offset:end]
	// Exif item の先頭 4 バイトは tiff_header_offset (通常 0)。skip。
	if len(raw) < 4 {
		return nil, ErrNoExif
	}
	tiffOff := binary.BigEndian.Uint32(raw[:4])
	start := 4 + int(tiffOff)
	if start >= len(raw) {
		return nil, ErrNoExif
	}
	return raw[start:], nil
}

// findExifItemID は iinf ボディから item_type == "Exif" の item_id を返す。
func findExifItemID(iinfBody []byte) (uint32, bool) {
	if len(iinfBody) < 4 {
		return 0, false
	}
	version := iinfBody[0]
	// FullBox version(1) + flags(3) = 4 bytes
	pos := 4
	// entry_count: v0 = 2bytes, v1 = 4bytes
	if version == 0 {
		if pos+2 > len(iinfBody) {
			return 0, false
		}
		pos += 2
	} else {
		if pos+4 > len(iinfBody) {
			return 0, false
		}
		pos += 4
	}

	for pos < len(iinfBody) {
		h, next, err := readBoxHeader(iinfBody, pos)
		if err != nil {
			return 0, false
		}
		if string(h.Type[:]) != "infe" {
			pos = next
			continue
		}
		infeStart := pos + h.HdrSize
		if infeStart+4 > next {
			pos = next
			continue
		}
		infeVersion := iinfBody[infeStart]
		ipos := infeStart + 4 // skip FullBox header

		switch infeVersion {
		case 2:
			// item_id(2) + protection_index(2) + item_type(4)
			if ipos+8 > next {
				pos = next
				continue
			}
			itemID := uint32(binary.BigEndian.Uint16(iinfBody[ipos : ipos+2]))
			typeStart := ipos + 4
			if string(iinfBody[typeStart:typeStart+4]) == "Exif" {
				return itemID, true
			}
		case 3:
			// item_id(4) + protection_index(2) + item_type(4)
			if ipos+10 > next {
				pos = next
				continue
			}
			itemID := binary.BigEndian.Uint32(iinfBody[ipos : ipos+4])
			typeStart := ipos + 6
			if string(iinfBody[typeStart:typeStart+4]) == "Exif" {
				return itemID, true
			}
		}
		pos = next
	}
	return 0, false
}

type ilocExtent struct {
	offset uint64
	length uint64
}

// findIlocExtent は iloc ボディから itemID の最初の extent を返す。
// 参考: ISO/IEC 14496-12 8.11.3 ItemLocationBox
func findIlocExtent(ilocBody []byte, itemID uint32) (ilocExtent, bool) {
	if len(ilocBody) < 4 {
		return ilocExtent{}, false
	}
	version := ilocBody[0]
	pos := 4 // skip FullBox header

	if pos+2 > len(ilocBody) {
		return ilocExtent{}, false
	}
	// byte 0: offset_size(4 bits) + length_size(4 bits)
	b := ilocBody[pos]
	offsetSize := int(b >> 4)
	lengthSize := int(b & 0x0F)
	pos++
	// byte 1: base_offset_size(4) + [index_size(4) or reserved(4)]
	b2 := ilocBody[pos]
	baseOffsetSize := int(b2 >> 4)
	indexSize := 0
	if version == 1 || version == 2 {
		indexSize = int(b2 & 0x0F)
	}
	pos++

	var itemCount uint32
	if version < 2 {
		if pos+2 > len(ilocBody) {
			return ilocExtent{}, false
		}
		itemCount = uint32(binary.BigEndian.Uint16(ilocBody[pos : pos+2]))
		pos += 2
	} else {
		if pos+4 > len(ilocBody) {
			return ilocExtent{}, false
		}
		itemCount = binary.BigEndian.Uint32(ilocBody[pos : pos+4])
		pos += 4
	}

	for i := uint32(0); i < itemCount; i++ {
		var id uint32
		if version < 2 {
			if pos+2 > len(ilocBody) {
				return ilocExtent{}, false
			}
			id = uint32(binary.BigEndian.Uint16(ilocBody[pos : pos+2]))
			pos += 2
		} else {
			if pos+4 > len(ilocBody) {
				return ilocExtent{}, false
			}
			id = binary.BigEndian.Uint32(ilocBody[pos : pos+4])
			pos += 4
		}

		if version == 1 || version == 2 {
			// construction_method: 2 bytes (reserved 12 + method 4)
			pos += 2
		}
		// data_reference_index: 2 bytes
		pos += 2
		// base_offset
		baseOffset := readUint(ilocBody, pos, baseOffsetSize)
		pos += baseOffsetSize
		// extent_count: 2 bytes
		if pos+2 > len(ilocBody) {
			return ilocExtent{}, false
		}
		extentCount := binary.BigEndian.Uint16(ilocBody[pos : pos+2])
		pos += 2

		for e := uint16(0); e < extentCount; e++ {
			if version == 1 || version == 2 {
				pos += indexSize
			}
			extentOffset := readUint(ilocBody, pos, offsetSize)
			pos += offsetSize
			extentLength := readUint(ilocBody, pos, lengthSize)
			pos += lengthSize

			if id == itemID && e == 0 {
				return ilocExtent{
					offset: baseOffset + extentOffset,
					length: extentLength,
				}, true
			}
		}
	}
	return ilocExtent{}, false
}

// readUint は [pos:pos+size] を big-endian で uint64 にする (size は 0..8)。
func readUint(data []byte, pos, size int) uint64 {
	if size == 0 || pos+size > len(data) {
		return 0
	}
	var v uint64
	for i := 0; i < size; i++ {
		v = (v << 8) | uint64(data[pos+i])
	}
	return v
}
