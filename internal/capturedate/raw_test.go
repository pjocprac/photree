package capturedate

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/pjocprac/photree/internal/scanner"
)

// buildMinimalTIFFWithDTO creates a TIFF byte blob with IFD0 → Exif SubIFD →
// DateTimeOriginal. 既存 e2e_us1_test.go の helper と同等の構造だがここは
// internal/capturedate テスト内から独立して使う。
func buildMinimalTIFFWithDTO(dateStr string) []byte {
	dto := dateStr + "\x00"
	data := make([]byte, 64+len(dto))
	copy(data[0:2], []byte("II"))
	binary.LittleEndian.PutUint16(data[2:4], 0x002A)
	binary.LittleEndian.PutUint32(data[4:8], 8)
	// IFD0: 1 entry = Exif SubIFD pointer (0x8769)
	binary.LittleEndian.PutUint16(data[8:10], 1)
	binary.LittleEndian.PutUint16(data[10:12], 0x8769)
	binary.LittleEndian.PutUint16(data[12:14], 4)
	binary.LittleEndian.PutUint32(data[14:18], 1)
	binary.LittleEndian.PutUint32(data[18:22], 26)
	// SubIFD @ 26: DateTimeOriginal (0x9003)
	binary.LittleEndian.PutUint16(data[26:28], 1)
	binary.LittleEndian.PutUint16(data[28:30], 0x9003)
	binary.LittleEndian.PutUint16(data[30:32], 2)
	binary.LittleEndian.PutUint32(data[32:36], uint32(len(dto)))
	binary.LittleEndian.PutUint32(data[36:40], 44)
	copy(data[44:], []byte(dto))
	return data
}

func TestResolve_TIFFBasedRawExtensions(t *testing.T) {
	// TIFF ベース RAW (CR2/NEF/ARW/DNG/ORF/RW2) は exif.Parse がそのまま通る。
	// 合成 TIFF バイトをそれぞれの拡張子で書き出して確認。
	exts := []string{".cr2", ".nef", ".arw", ".dng", ".orf", ".rw2"}
	for _, ext := range exts {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "RAW"+ext)
			tiff := buildMinimalTIFFWithDTO("2025:03:14 12:00:00")
			if err := os.WriteFile(path, tiff, 0644); err != nil {
				t.Fatal(err)
			}
			info, _ := os.Stat(path)
			mf := &scanner.MediaFile{
				SourcePath: path,
				Ext:        ext,
				ModTime:    info.ModTime(),
			}
			got := Resolve(mf)
			if got.Source != SourceDateTimeOriginal && got.Source != SourceSubSecDateTimeOriginal {
				t.Errorf("%s: got source %v, want DateTimeOriginal/SubSecDateTimeOriginal", ext, got.Source)
			}
			if got.Time.Year() != 2025 || int(got.Time.Month()) != 3 || got.Time.Day() != 14 {
				t.Errorf("%s: unexpected time %v", ext, got.Time)
			}
		})
	}
}

func TestResolve_RAF(t *testing.T) {
	// RAF header: "FUJIFILMCCD-RAW " (16) + filler (0x10..0x54) + jpeg_offset(4) + jpeg_length(4)
	// +0x5C offset から JPEG 本体を置く。
	tiff := buildMinimalTIFFWithDTO("2024:11:30 15:00:00")
	jpeg := buildJPEGWrapper(tiff)

	header := make([]byte, 0x5C)
	copy(header, []byte("FUJIFILMCCD-RAW "))
	jpegOffset := uint32(0x5C)
	binary.BigEndian.PutUint32(header[0x54:0x58], jpegOffset)
	binary.BigEndian.PutUint32(header[0x58:0x5C], uint32(len(jpeg)))

	raf := append(append([]byte{}, header...), jpeg...)

	dir := t.TempDir()
	path := filepath.Join(dir, "IMG.raf")
	if err := os.WriteFile(path, raf, 0644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	mf := &scanner.MediaFile{SourcePath: path, Ext: ".raf", ModTime: info.ModTime()}
	got := Resolve(mf)
	if got.Time.Year() != 2024 || int(got.Time.Month()) != 11 {
		t.Errorf("RAF: unexpected time %v (source=%v)", got.Time, got.Source)
	}
}

func TestResolve_RAFWithoutMagic(t *testing.T) {
	// マジック無し → mtime フォールバック
	dir := t.TempDir()
	path := filepath.Join(dir, "fake.raf")
	if err := os.WriteFile(path, []byte("not a raf"), 0644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	mf := &scanner.MediaFile{SourcePath: path, Ext: ".raf", ModTime: info.ModTime()}
	got := Resolve(mf)
	if got.Source != SourceMtime {
		t.Errorf("without magic should fallback to mtime: got %v", got.Source)
	}
}

// buildJPEGWrapper wraps a TIFF byte blob in a minimal JPEG (SOI + APP1 Exif + SOS + EOI).
func buildJPEGWrapper(tiff []byte) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xFF, 0xD8})
	buf.Write([]byte{0xFF, 0xE1})
	payload := append([]byte("Exif\x00\x00"), tiff...)
	binary.Write(&buf, binary.BigEndian, uint16(2+len(payload)))
	buf.Write(payload)
	buf.Write([]byte{0xFF, 0xDA, 0x00, 0x02, 0xFF, 0xD9})
	return buf.Bytes()
}

func TestResolve_WebP(t *testing.T) {
	tiff := buildMinimalTIFFWithDTO("2023:09:10 08:15:30")
	data := buildWebPWithEXIF(tiff)

	dir := t.TempDir()
	path := filepath.Join(dir, "photo.webp")
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	mf := &scanner.MediaFile{SourcePath: path, Ext: ".webp", ModTime: info.ModTime()}
	got := Resolve(mf)
	if got.Time.Year() != 2023 || int(got.Time.Month()) != 9 {
		t.Errorf("WebP: unexpected time %v (source=%v)", got.Time, got.Source)
	}
}

func TestResolve_WebPWithoutEXIF(t *testing.T) {
	// EXIF チャンク無しの WebP → mtime フォールバック
	data := buildWebPNoEXIF()
	dir := t.TempDir()
	path := filepath.Join(dir, "plain.webp")
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	mf := &scanner.MediaFile{SourcePath: path, Ext: ".webp", ModTime: info.ModTime()}
	got := Resolve(mf)
	if got.Source != SourceMtime {
		t.Errorf("no-EXIF WebP should fallback to mtime: got %v", got.Source)
	}
}

// buildWebPWithEXIF は RIFF + WEBP + EXIF(tiff) の最小 WebP を組み立てる。
func buildWebPWithEXIF(tiff []byte) []byte {
	var body bytes.Buffer
	body.WriteString("EXIF")
	binary.Write(&body, binary.LittleEndian, uint32(len(tiff)))
	body.Write(tiff)
	if len(tiff)%2 == 1 {
		body.WriteByte(0)
	}

	payload := append([]byte("WEBP"), body.Bytes()...)
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	binary.Write(&buf, binary.LittleEndian, uint32(len(payload)))
	buf.Write(payload)
	return buf.Bytes()
}

// buildWebPNoEXIF は EXIF 無しの WebP (VP8 ダミーチャンクのみ)。
func buildWebPNoEXIF() []byte {
	var body bytes.Buffer
	body.WriteString("VP8 ")
	dummy := []byte{0, 1, 2, 3}
	binary.Write(&body, binary.LittleEndian, uint32(len(dummy)))
	body.Write(dummy)
	payload := append([]byte("WEBP"), body.Bytes()...)
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	binary.Write(&buf, binary.LittleEndian, uint32(len(payload)))
	buf.Write(payload)
	return buf.Bytes()
}
