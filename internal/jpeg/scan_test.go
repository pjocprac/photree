package jpeg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// buildJPEG は SOI + optional APP0 + APP1(Exif) + SOS を含む最小の JPEG バイト列を作る。
// tiffBody は APP1 payload の "Exif\0\0" 以降に書かれるバイト列 (TIFF 本体の差し込み)。
// tiffBody が nil のときは APP1 を書かない。
func buildJPEG(tiffBody []byte) []byte {
	var buf bytes.Buffer
	// SOI
	buf.Write([]byte{0xFF, 0xD8})
	// APP0 (JFIF) — 一部の JPEG にある
	buf.Write([]byte{0xFF, 0xE0})
	binary.Write(&buf, binary.BigEndian, uint16(2+5+9))
	buf.Write([]byte("JFIF\x00"))
	buf.Write([]byte{1, 1, 0, 0, 72, 0, 72, 0, 0})
	// APP1 Exif (optional)
	if tiffBody != nil {
		buf.Write([]byte{0xFF, 0xE1})
		payload := append([]byte("Exif\x00\x00"), tiffBody...)
		binary.Write(&buf, binary.BigEndian, uint16(2+len(payload)))
		buf.Write(payload)
	}
	// SOS
	buf.Write([]byte{0xFF, 0xDA})
	binary.Write(&buf, binary.BigEndian, uint16(2))
	// EOI
	buf.Write([]byte{0xFF, 0xD9})
	return buf.Bytes()
}

func TestExtractEXIF_FindsAPP1(t *testing.T) {
	tiff := []byte{'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00, 0, 0, 0, 0, 0, 0}
	data := buildJPEG(tiff)
	got, err := ExtractEXIF(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ExtractEXIF: %v", err)
	}
	if !bytes.Equal(got, tiff) {
		t.Errorf("tiff mismatch: got %x", got)
	}
}

func TestExtractEXIF_NoAPP1(t *testing.T) {
	data := buildJPEG(nil)
	_, err := ExtractEXIF(bytes.NewReader(data))
	if !errors.Is(err, ErrNoExif) {
		t.Errorf("expected ErrNoExif, got %v", err)
	}
}

func TestExtractEXIF_NotJPEG(t *testing.T) {
	data := []byte{0, 1, 2, 3, 4, 5}
	_, err := ExtractEXIF(bytes.NewReader(data))
	if !errors.Is(err, ErrNotJPEG) {
		t.Errorf("expected ErrNotJPEG, got %v", err)
	}
}

func TestExtractEXIF_ShortSOI(t *testing.T) {
	_, err := ExtractEXIF(bytes.NewReader([]byte{0xFF}))
	if !errors.Is(err, ErrNotJPEG) {
		t.Errorf("expected ErrNotJPEG for short input, got %v", err)
	}
}

func TestExtractEXIF_APP1ButNotExif(t *testing.T) {
	// APP1 with "XMP " prefix instead of "Exif\0\0"
	var buf bytes.Buffer
	buf.Write([]byte{0xFF, 0xD8})
	buf.Write([]byte{0xFF, 0xE1})
	payload := append([]byte("http://ns.adobe.com/xap/1.0/\x00"), []byte("<xmp></xmp>")...)
	binary.Write(&buf, binary.BigEndian, uint16(2+len(payload)))
	buf.Write(payload)
	buf.Write([]byte{0xFF, 0xDA, 0x00, 0x02, 0xFF, 0xD9})

	_, err := ExtractEXIF(bytes.NewReader(buf.Bytes()))
	if !errors.Is(err, ErrNoExif) {
		t.Errorf("expected ErrNoExif when APP1 is XMP, got %v", err)
	}
}
