package webp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// buildWebP は ヘッダ (RIFF + size + WEBP) と与えられたチャンク群を結合する。
func buildWebP(chunks ...[]byte) []byte {
	body := bytes.Join(chunks, nil)
	payload := append([]byte("WEBP"), body...)
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	binary.Write(&buf, binary.LittleEndian, uint32(len(payload)))
	buf.Write(payload)
	return buf.Bytes()
}

// buildChunk は FourCC + size + data + pad (奇数サイズなら 0 byte) を返す。
func buildChunk(typ string, data []byte) []byte {
	var buf bytes.Buffer
	buf.WriteString(typ)
	binary.Write(&buf, binary.LittleEndian, uint32(len(data)))
	buf.Write(data)
	if len(data)%2 == 1 {
		buf.WriteByte(0)
	}
	return buf.Bytes()
}

func TestExtractEXIF_FindsEXIFChunk(t *testing.T) {
	tiff := []byte{'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00}
	data := buildWebP(
		buildChunk("VP8X", []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}), // 10 bytes, even, no pad
		buildChunk("EXIF", tiff),
	)
	got, err := ExtractEXIF(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ExtractEXIF: %v", err)
	}
	if !bytes.Equal(got, tiff) {
		t.Errorf("mismatch: got %x want %x", got, tiff)
	}
}

func TestExtractEXIF_SkipsOddSizedChunks(t *testing.T) {
	// 奇数サイズのチャンクが EXIF より前にある場合、パディングを正しく読み飛ばせるか。
	tiff := []byte{'I', 'I', 0x2A, 0x00}
	data := buildWebP(
		buildChunk("ICCP", []byte{0x01, 0x02, 0x03}), // 3 bytes (odd → +1 pad)
		buildChunk("EXIF", tiff),
	)
	got, err := ExtractEXIF(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ExtractEXIF: %v", err)
	}
	if !bytes.Equal(got, tiff) {
		t.Errorf("got %x want %x", got, tiff)
	}
}

func TestExtractEXIF_NoEXIF(t *testing.T) {
	data := buildWebP(
		buildChunk("VP8 ", []byte{1, 2, 3, 4}),
	)
	_, err := ExtractEXIF(bytes.NewReader(data))
	if !errors.Is(err, ErrNoExif) {
		t.Errorf("expected ErrNoExif, got %v", err)
	}
}

func TestExtractEXIF_NotWebP(t *testing.T) {
	data := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	_, err := ExtractEXIF(bytes.NewReader(data))
	if !errors.Is(err, ErrNotWebP) {
		t.Errorf("expected ErrNotWebP, got %v", err)
	}
}

func TestExtractEXIF_TruncatedHeader(t *testing.T) {
	_, err := ExtractEXIF(bytes.NewReader([]byte("RIFF")))
	if !errors.Is(err, ErrNotWebP) {
		t.Errorf("expected ErrNotWebP for truncated: got %v", err)
	}
}
