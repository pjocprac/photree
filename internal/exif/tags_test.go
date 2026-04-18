package exif

import (
	"testing"
	"time"
)

func TestParseDateTime_LocalOnly(t *testing.T) {
	got, err := ParseDateTime("2025:03:14 12:34:56", "", "")
	if err != nil {
		t.Fatalf("ParseDateTime: %v", err)
	}
	if got.Year() != 2025 || got.Month() != time.March || got.Day() != 14 ||
		got.Hour() != 12 || got.Minute() != 34 || got.Second() != 56 {
		t.Errorf("unexpected time: %v", got)
	}
	if got.Location() != time.Local {
		t.Errorf("expected Local timezone, got %v", got.Location())
	}
}

func TestParseDateTime_WithSubSec(t *testing.T) {
	got, err := ParseDateTime("2025:03:14 12:34:56", "123", "")
	if err != nil {
		t.Fatalf("ParseDateTime: %v", err)
	}
	// 123 ms 相当 = 123_000_000 ns. But ".999999999" 扱いなので 123 は ".123" となる.
	// Check nanosecond 部を検証: "2025:03:14 12:34:56.123" → 123_000_000 ns
	if ns := got.Nanosecond(); ns != 123_000_000 {
		t.Errorf("nanosecond: got %d want 123000000", ns)
	}
}

func TestParseDateTime_WithOffset(t *testing.T) {
	got, err := ParseDateTime("2025:03:14 12:34:56", "", "+09:00")
	if err != nil {
		t.Fatalf("ParseDateTime: %v", err)
	}
	// JST 12:34:56 = UTC 03:34:56
	utc := got.UTC()
	if utc.Hour() != 3 || utc.Minute() != 34 || utc.Second() != 56 {
		t.Errorf("expected UTC 03:34:56, got %v", utc)
	}
}

func TestParseDateTime_Empty(t *testing.T) {
	if _, err := ParseDateTime("", "", ""); err == nil {
		t.Error("expected error on empty")
	}
}

func TestParseDateTime_Bogus(t *testing.T) {
	if _, err := ParseDateTime("not a date", "", ""); err == nil {
		t.Error("expected error on bogus input")
	}
}

func TestExtractCaptureTime_DateTimeOriginal(t *testing.T) {
	ifd := map[uint16]Entry{
		TagDateTimeOriginal: asciiEntry(TagDateTimeOriginal, "2025:03:14 12:34:56\x00"),
	}
	got, source, ok := ExtractCaptureTime(ifd)
	if !ok {
		t.Fatal("expected ok")
	}
	if source != DateSourceDateTimeOriginal {
		t.Errorf("source: got %v want DateTimeOriginal", source)
	}
	if got.Year() != 2025 {
		t.Errorf("year: got %d", got.Year())
	}
}

func TestExtractCaptureTime_SubSecPresent(t *testing.T) {
	ifd := map[uint16]Entry{
		TagDateTimeOriginal:   asciiEntry(TagDateTimeOriginal, "2025:03:14 12:34:56\x00"),
		TagSubSecTimeOriginal: asciiEntry(TagSubSecTimeOriginal, "123\x00"),
	}
	_, source, ok := ExtractCaptureTime(ifd)
	if !ok {
		t.Fatal("expected ok")
	}
	if source != DateSourceSubSecDateTimeOriginal {
		t.Errorf("source: got %v want SubSecDateTimeOriginal", source)
	}
}

func TestExtractCaptureTime_OffsetCountsAsSubSec(t *testing.T) {
	ifd := map[uint16]Entry{
		TagDateTimeOriginal:   asciiEntry(TagDateTimeOriginal, "2025:03:14 12:34:56\x00"),
		TagOffsetTimeOriginal: asciiEntry(TagOffsetTimeOriginal, "+09:00\x00"),
	}
	_, source, ok := ExtractCaptureTime(ifd)
	if !ok {
		t.Fatal("expected ok")
	}
	if source != DateSourceSubSecDateTimeOriginal {
		t.Errorf("source: got %v want SubSecDateTimeOriginal (with offset)", source)
	}
}

func TestExtractCaptureTime_NoDTO(t *testing.T) {
	ifd := map[uint16]Entry{}
	if _, _, ok := ExtractCaptureTime(ifd); ok {
		t.Error("expected not ok when DTO missing")
	}
}

func TestExtractCreateDate(t *testing.T) {
	ifd := map[uint16]Entry{
		TagCreateDate: asciiEntry(TagCreateDate, "2024:01:02 08:09:10\x00"),
	}
	got, ok := ExtractCreateDate(ifd)
	if !ok {
		t.Fatal("expected ok")
	}
	if got.Year() != 2024 || got.Month() != time.January || got.Day() != 2 {
		t.Errorf("unexpected date: %v", got)
	}
}

func TestExtractCreateDate_Missing(t *testing.T) {
	if _, ok := ExtractCreateDate(map[uint16]Entry{}); ok {
		t.Error("expected not ok")
	}
}

func asciiEntry(id uint16, value string) Entry {
	return Entry{
		ID:    id,
		Type:  2, // ASCII
		Count: uint32(len(value)),
		Raw:   []byte(value),
	}
}
