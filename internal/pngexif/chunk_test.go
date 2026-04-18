package pngexif

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func buildPNG(chunks ...[]byte) []byte {
	var buf bytes.Buffer
	buf.Write(pngSignature)
	for _, c := range chunks {
		buf.Write(c)
	}
	return buf.Bytes()
}

// buildChunk: length(4) + type(4) + data + crc(4, zero-padded for tests)
func buildChunk(typ string, data []byte) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.BigEndian, uint32(len(data)))
	buf.WriteString(typ)
	buf.Write(data)
	buf.Write([]byte{0, 0, 0, 0}) // CRC placeholder
	return buf.Bytes()
}

func TestExtractEXIF_FindsChunk(t *testing.T) {
	tiff := []byte{'I', 'I', 0x2A, 0x00, 0, 0, 0, 0}
	data := buildPNG(
		buildChunk("IHDR", make([]byte, 13)),
		buildChunk("eXIf", tiff),
		buildChunk("IEND", nil),
	)
	got, err := ExtractEXIF(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ExtractEXIF: %v", err)
	}
	if !bytes.Equal(got, tiff) {
		t.Errorf("mismatch: got %x want %x", got, tiff)
	}
}

func TestExtractEXIF_NoChunk(t *testing.T) {
	data := buildPNG(
		buildChunk("IHDR", make([]byte, 13)),
		buildChunk("IDAT", []byte{1, 2, 3}),
		buildChunk("IEND", nil),
	)
	_, err := ExtractEXIF(bytes.NewReader(data))
	if !errors.Is(err, ErrNoExif) {
		t.Errorf("expected ErrNoExif, got %v", err)
	}
}

func TestExtractEXIF_NotPNG(t *testing.T) {
	_, err := ExtractEXIF(bytes.NewReader([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8}))
	if !errors.Is(err, ErrNotPNG) {
		t.Errorf("expected ErrNotPNG, got %v", err)
	}
}
