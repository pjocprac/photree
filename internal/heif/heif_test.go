package heif

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// buildBox は size+type header を付けて body をラップする。
func buildBox(typ string, body []byte) []byte {
	var buf bytes.Buffer
	total := uint32(8 + len(body))
	binary.Write(&buf, binary.BigEndian, total)
	buf.WriteString(typ)
	buf.Write(body)
	return buf.Bytes()
}

// buildFullBox は FullBox (version+flags) を先頭に付けた body を作る。
func buildFullBox(typ string, version byte, innerBody []byte) []byte {
	body := make([]byte, 4+len(innerBody))
	body[0] = version
	// flags = 0
	copy(body[4:], innerBody)
	return buildBox(typ, body)
}

func TestReadBoxHeader_Basic(t *testing.T) {
	data := buildBox("ftyp", []byte("heic"))
	h, next, err := readBoxHeader(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	if string(h.Type[:]) != "ftyp" {
		t.Errorf("type: %q", h.Type)
	}
	if next != len(data) {
		t.Errorf("next: got %d want %d", next, len(data))
	}
}

func TestFindChildBox(t *testing.T) {
	a := buildBox("ABCD", []byte("a"))
	b := buildBox("FOUR", []byte("target"))
	c := buildBox("LAST", []byte("c"))
	parent := append(append([]byte{}, a...), append(b, c...)...)

	got, ok := findChildBox(parent, "FOUR")
	if !ok {
		t.Fatal("expected to find FOUR")
	}
	if string(got) != "target" {
		t.Errorf("body: %q", got)
	}
}

func TestExtractEXIF_MinimalHEIF(t *testing.T) {
	// Build minimal HEIF:
	//   ftyp
	//   meta (FullBox v0)
	//     iinf (FullBox v0)
	//       entry_count = 1 (2 bytes)
	//       infe (FullBox v2)
	//         item_id = 1, protection_index = 0, item_type = "Exif", item_name = ""
	//     iloc (FullBox v0)
	//       offset_size=4 length_size=4 base_offset_size=0
	//       item_count=1
	//       item_id=1, data_ref_index=0, base_offset=(empty), extent_count=1, extent_offset=?, extent_length=?
	//   (exif payload): 4 bytes tiff_header_offset=0 + TIFF "II..."
	tiff := []byte{'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00, 0, 0, 0, 0, 0, 0}
	exifPayload := append([]byte{0, 0, 0, 0}, tiff...)

	// Build infe v2: version=2 flags=0 + item_id(2)=1 + protection_index(2)=0 + item_type(4)="Exif" + item_name(null)
	infeInner := []byte{}
	infeInner = append(infeInner, 0, 0)                        // item_id = 1
	binary.BigEndian.PutUint16(infeInner[0:2], 1)
	infeInner = append(infeInner, 0, 0)                        // protection_index
	infeInner = append(infeInner, 'E', 'x', 'i', 'f')          // item_type
	infeInner = append(infeInner, 0)                           // item_name ""
	infe := buildFullBox("infe", 2, infeInner)

	iinfInner := []byte{0, 1} // entry_count = 1 (v0)
	iinfInner = append(iinfInner, infe...)
	iinf := buildFullBox("iinf", 0, iinfInner)

	// iloc v0 body:
	//   byte0: offset_size<<4|length_size  = 0x44
	//   byte1: base_offset_size<<4|reserved = 0x00
	//   item_count(2) = 1
	//   item_id(2)=1 data_ref(2)=0 base_offset(0bytes) extent_count(2)=1
	//   extent_offset(4)=<payloadOffset> extent_length(4)=<len(exifPayload)>
	ilocInner := []byte{0x44, 0x00, 0, 1, 0, 1, 0, 0, 0, 1}
	// extent_offset + extent_length — 仮置きしてあとで埋める
	ilocInner = append(ilocInner, 0, 0, 0, 0)
	ilocInner = append(ilocInner, 0, 0, 0, 0)
	iloc := buildFullBox("iloc", 0, ilocInner)

	// meta body = FullBox header + iinf + iloc
	metaInner := append([]byte{}, iinf...)
	metaInner = append(metaInner, iloc...)
	meta := buildFullBox("meta", 0, metaInner)

	ftyp := buildBox("ftyp", []byte("heic\x00\x00\x00\x00mif1heic"))

	// Combine
	data := append([]byte{}, ftyp...)
	data = append(data, meta...)
	payloadOffset := len(data)
	data = append(data, exifPayload...)

	// 埋め: iloc の extent_offset と extent_length を正しい値にする
	// meta box body 内での ilocInner の位置を特定してもいいが、
	// data に対する絶対位置を使うため、ilocInner offset 最後の 8 bytes を書き換える必要がある。
	// data の末尾から探す: iloc box 内の "extent_offset" は meta の深いところ。
	// 単純に data 全体を stream にして書き換える: iloc inner 開始を計算するのは大変なので、
	// ここでは事前に固定の長さを前提に上書きする。
	//
	// ilocInner の構造:
	//   [0]=0x44 [1]=0x00 [2..3]=item_count=1 [4..5]=item_id=1 [6..7]=data_ref=0
	//   [8..9]=extent_count=1 [10..13]=extent_offset [14..17]=extent_length
	// iloc body = FullBox(4) + ilocInner(18) = 22 bytes
	// iloc box = 8 header + 22 body = 30 bytes
	// meta inner = FullBox(4) + iinf(box) + iloc(box) = iinf_len + 30 + 4
	// meta box offset in data = len(ftyp)
	iinfBoxLen := len(iinf)
	ilocOffsetInData := len(ftyp) + 8 /*meta hdr*/ + 4 /*meta FullBox*/ + iinfBoxLen + 8 /*iloc hdr*/ + 4 /*iloc FullBox*/
	// within iloc inner, extent_offset is at offset 10
	extentOffsetPos := ilocOffsetInData + 10
	extentLengthPos := ilocOffsetInData + 14
	binary.BigEndian.PutUint32(data[extentOffsetPos:extentOffsetPos+4], uint32(payloadOffset))
	binary.BigEndian.PutUint32(data[extentLengthPos:extentLengthPos+4], uint32(len(exifPayload)))

	got, err := ExtractEXIF(data)
	if err != nil {
		t.Fatalf("ExtractEXIF: %v (data len=%d)", err, len(data))
	}
	if !bytes.Equal(got, tiff) {
		t.Errorf("tiff mismatch: got %x want %x", got, tiff)
	}
}

func TestExtractEXIF_NotBMFF(t *testing.T) {
	_, err := ExtractEXIF([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	if !errors.Is(err, ErrNotBMFF) {
		t.Errorf("expected ErrNotBMFF, got %v", err)
	}
}

func TestExtractEXIF_NoMeta(t *testing.T) {
	ftyp := buildBox("ftyp", []byte("heic\x00\x00\x00\x00mif1heic"))
	_, err := ExtractEXIF(ftyp)
	if !errors.Is(err, ErrNoExif) {
		t.Errorf("expected ErrNoExif, got %v", err)
	}
}
