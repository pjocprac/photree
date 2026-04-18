package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Test_US1_BasicSort は撮影日 (JPEG EXIF or mtime) で振り分けられることを確認する。
func Test_US1_BasicSort(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// ファイル1: .txt (EXIF なし) → mtime で振り分け
	txtPath := filepath.Join(src, "plain.txt")
	writeFile(t, txtPath, []byte("plain"))
	mtime := time.Date(2024, 6, 15, 10, 0, 0, 0, time.Local)
	if err := os.Chtimes(txtPath, mtime, mtime); err != nil {
		t.Fatal(err)
	}

	// ファイル2: 合成 JPEG with EXIF DateTimeOriginal = 2025-03-14
	jpegPath := filepath.Join(src, "IMG_1234.jpg")
	writeFile(t, jpegPath, buildJPEGWithEXIF(t, "2025:03:14 12:34:56"))

	var stdout, stderr bytes.Buffer
	exitCode := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}

	// target の構造を確認
	assertFileExists(t, filepath.Join(dst, "2024", "2024-06-15", "plain.txt"))
	assertFileExists(t, filepath.Join(dst, "2025", "2025-03-14", "IMG_1234.jpg"))
	// source が空になっている
	entries, _ := os.ReadDir(src)
	if len(entries) != 0 {
		t.Errorf("source should be empty, got %d entries", len(entries))
	}
	// サマリ
	if !strings.Contains(stdout.String(), "2 photos/movies imported (0 skipped as duplicates)") {
		t.Errorf("summary missing or wrong: %q", stdout.String())
	}
}

func Test_US1_MtimeFallbackReported(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	txtPath := filepath.Join(src, "foo.xyz")
	writeFile(t, txtPath, []byte("hi"))
	mtime := time.Date(2023, 5, 1, 0, 0, 0, 0, time.Local)
	os.Chtimes(txtPath, mtime, mtime)

	var stdout, stderr bytes.Buffer
	if exitCode := run("photree", []string{"-y", "-v", src, dst}, nil, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}

	if !strings.Contains(stdout.String(), "[mtime]") {
		t.Errorf("verbose output should report [mtime]: %q", stdout.String())
	}
	assertFileExists(t, filepath.Join(dst, "2023", "2023-05-01", "foo.xyz"))
}

func Test_US1_HEICUsesExifOverMtime(t *testing.T) {
	// HEIF ファイル (合成) with EXIF DateTimeOriginal = 2025-07-04.
	// mtime は今日。EXIF の日付が勝つことを確認 (バグ修正の本丸)。
	src := t.TempDir()
	dst := t.TempDir()
	heicPath := filepath.Join(src, "iPhone.HEIC")
	writeFile(t, heicPath, buildHEIFWithEXIF(t, "2025:07:04 10:00:00"))
	// mtime を今日に偽装 (クラウド同期で mtime が取り込み日にリセットされたケース)
	now := time.Now()
	os.Chtimes(heicPath, now, now)

	var stdout, stderr bytes.Buffer
	if exitCode := run("photree", []string{"-y", src, dst}, nil, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("exit=%d stderr=%s", exitCode, stderr.String())
	}

	// 2025-07-04 に置かれているべき (今日の日付ではない)
	want := filepath.Join(dst, "2025", "2025-07-04", "iPhone.HEIC")
	assertFileExists(t, want)
}

func Test_US1_DryRunLeavesSourceUntouched(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	path := filepath.Join(src, "x.jpg")
	writeFile(t, path, buildJPEGWithEXIF(t, "2025:01:01 00:00:00"))

	var stdout, stderr bytes.Buffer
	if exitCode := run("photree", []string{"-y", "-n", src, dst}, nil, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("exit=%d", exitCode)
	}

	// source にファイルが残っている
	if _, err := os.Stat(path); err != nil {
		t.Errorf("source should be unchanged: %v", err)
	}
	// target は空
	entries, _ := os.ReadDir(dst)
	if len(entries) != 0 {
		t.Errorf("target should be empty in dry-run, got %d entries", len(entries))
	}
	if !strings.Contains(stdout.String(), "[dry-run]") {
		t.Errorf("output missing [dry-run] prefix: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "would be imported") {
		t.Errorf("dry-run summary missing: %q", stdout.String())
	}
}

func Test_US1_InvalidArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exitCode := run("photree", []string{"-y"}, nil, &stdout, &stderr); exitCode != 2 {
		t.Errorf("no-args exit: got %d want 2", exitCode)
	}
	stdout.Reset()
	stderr.Reset()
	if exitCode := run("photree", []string{"-y", "-h"}, nil, &stdout, &stderr); exitCode != 0 {
		t.Errorf("-h exit: got %d want 0", exitCode)
	}
	if !strings.Contains(stdout.String(), "Usage:") {
		t.Errorf("-h output missing Usage: %q", stdout.String())
	}
}

func Test_US1_SourceInsideTargetRejected(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "inner")
	if err := os.MkdirAll(inside, 0755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	exit := run("photree", []string{"-y", inside, root}, nil, &stdout, &stderr)
	if exit != 2 {
		t.Errorf("exit: got %d want 2", exit)
	}
	if !strings.Contains(stderr.String(), "inside target") {
		t.Errorf("stderr missing reason: %q", stderr.String())
	}
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
}

func assertFileExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Errorf("expected file at %s: %v", path, err)
	}
}

// buildJPEGWithEXIF creates a minimal JPEG with APP1 Exif containing DateTimeOriginal.
func buildJPEGWithEXIF(t *testing.T, dateStr string) []byte {
	t.Helper()
	tiff := buildMinimalTIFFWithDTO(dateStr)

	var buf bytes.Buffer
	buf.Write([]byte{0xFF, 0xD8})
	// APP1
	buf.Write([]byte{0xFF, 0xE1})
	payload := append([]byte("Exif\x00\x00"), tiff...)
	binary.Write(&buf, binary.BigEndian, uint16(2+len(payload)))
	buf.Write(payload)
	// SOS + EOI
	buf.Write([]byte{0xFF, 0xDA, 0x00, 0x02, 0xFF, 0xD9})
	return buf.Bytes()
}

// buildMinimalTIFFWithDTO は IFD0 → Exif SubIFD → DateTimeOriginal を持つ TIFF ブロックを作る。
// dateStr は "YYYY:MM:DD HH:MM:SS" (NUL 付加は関数内で)。
func buildMinimalTIFFWithDTO(dateStr string) []byte {
	// Little endian.
	// Layout:
	//   [0..7]    header (II, 0x002A, IFD0 offset=8)
	//   [8..9]    IFD0 count = 1
	//   [10..21]  IFD0 entry: tag=0x8769, type=4, count=1, value=offset of SubIFD=26
	//   [22..25]  IFD0 next = 0
	//   [26..27]  SubIFD count = 1
	//   [28..39]  SubIFD entry: tag=0x9003, type=2, count=N, valueOffset=N (external if > 4)
	//   [40..43]  SubIFD next = 0
	//   [44..]    DTO string (null-terminated)
	dto := dateStr + "\x00"
	data := make([]byte, 64+len(dto))

	// TIFF header
	copy(data[0:2], []byte("II"))
	binary.LittleEndian.PutUint16(data[2:4], 0x002A)
	binary.LittleEndian.PutUint32(data[4:8], 8)

	// IFD0
	binary.LittleEndian.PutUint16(data[8:10], 1) // count=1
	binary.LittleEndian.PutUint16(data[10:12], 0x8769)
	binary.LittleEndian.PutUint16(data[12:14], 4) // LONG
	binary.LittleEndian.PutUint32(data[14:18], 1) // count=1
	binary.LittleEndian.PutUint32(data[18:22], 26)
	// next IFD = 0 (22..25 already zero)

	// SubIFD @ 26
	binary.LittleEndian.PutUint16(data[26:28], 1)      // count=1
	binary.LittleEndian.PutUint16(data[28:30], 0x9003) // DTO
	binary.LittleEndian.PutUint16(data[30:32], 2)      // ASCII
	binary.LittleEndian.PutUint32(data[32:36], uint32(len(dto)))
	binary.LittleEndian.PutUint32(data[36:40], 44) // value offset
	// SubIFD next @ 40..43 = 0

	copy(data[44:], []byte(dto))
	return data
}

// buildHEIFWithEXIF creates a minimal HEIF with a meta/iinf/iloc referencing an Exif item.
func buildHEIFWithEXIF(t *testing.T, dateStr string) []byte {
	t.Helper()
	tiff := buildMinimalTIFFWithDTO(dateStr)
	exifPayload := append([]byte{0, 0, 0, 0}, tiff...) // 4 bytes tiff_header_offset=0 + TIFF

	// infe v2: version(1) + flags(3) + item_id(2)=1 + protection_index(2)=0 + item_type(4)="Exif" + item_name(null)
	infeInner := make([]byte, 0, 16)
	infeInner = append(infeInner, 0, 0) // item_id
	binary.BigEndian.PutUint16(infeInner[0:2], 1)
	infeInner = append(infeInner, 0, 0)
	infeInner = append(infeInner, 'E', 'x', 'i', 'f')
	infeInner = append(infeInner, 0)
	infe := box("infe", fullBoxBody(2, infeInner))

	iinfInner := []byte{0, 1}
	iinfInner = append(iinfInner, infe...)
	iinf := box("iinf", fullBoxBody(0, iinfInner))

	// iloc placeholder
	ilocInner := []byte{0x44, 0x00, 0, 1, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0}
	iloc := box("iloc", fullBoxBody(0, ilocInner))

	metaInner := append(iinf, iloc...)
	meta := box("meta", fullBoxBody(0, metaInner))
	ftyp := box("ftyp", []byte("heic\x00\x00\x00\x00mif1heic"))

	data := append(ftyp, meta...)
	payloadOffset := len(data)
	data = append(data, exifPayload...)

	// iloc の extent_offset/length を埋める
	// meta body 内の iloc body 内の ilocInner 先頭位置を計算
	ilocOffsetInData := len(ftyp) + 8 /*meta hdr*/ + 4 /*meta FullBox*/ + len(iinf) + 8 /*iloc hdr*/ + 4 /*iloc FullBox*/
	binary.BigEndian.PutUint32(data[ilocOffsetInData+10:ilocOffsetInData+14], uint32(payloadOffset))
	binary.BigEndian.PutUint32(data[ilocOffsetInData+14:ilocOffsetInData+18], uint32(len(exifPayload)))
	return data
}

func box(typ string, body []byte) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.BigEndian, uint32(8+len(body)))
	buf.WriteString(typ)
	buf.Write(body)
	return buf.Bytes()
}

func fullBoxBody(version byte, inner []byte) []byte {
	out := make([]byte, 4+len(inner))
	out[0] = version
	copy(out[4:], inner)
	return out
}
