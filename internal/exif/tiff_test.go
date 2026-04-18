package exif

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestParse_LittleEndian(t *testing.T) {
	// II, 0x002A, IFD0@offset=8, count=0, next=0
	data := []byte{
		'I', 'I',
		0x2A, 0x00,
		0x08, 0x00, 0x00, 0x00,
		0x00, 0x00, // count = 0
		0x00, 0x00, 0x00, 0x00, // next = 0
	}
	tiff, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if tiff.Order() != binary.LittleEndian {
		t.Errorf("expected little endian")
	}
	entries, err := tiff.IFD0()
	if err != nil {
		t.Fatalf("IFD0: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("expected 0 entries, got %d", len(entries))
	}
}

func TestParse_BigEndian(t *testing.T) {
	data := []byte{
		'M', 'M',
		0x00, 0x2A,
		0x00, 0x00, 0x00, 0x08,
		0x00, 0x00, // count = 0
		0x00, 0x00, 0x00, 0x00,
	}
	tiff, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if tiff.Order() != binary.BigEndian {
		t.Errorf("expected big endian")
	}
}

func TestParse_RejectsBadMagic(t *testing.T) {
	cases := [][]byte{
		{},
		{'I'},
		{'I', 'I', 0x00, 0x00, 0, 0, 0, 8},  // wrong magic
		{'X', 'Y', 0x2A, 0x00, 0, 0, 0, 8},  // wrong byte order
	}
	for i, data := range cases {
		if _, err := Parse(data); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

func TestReadIFD_DetectsHugeEntryCount(t *testing.T) {
	// count = 10000 (> maxIFDEntries)
	data := make([]byte, 128)
	copy(data, []byte{'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00})
	binary.LittleEndian.PutUint16(data[8:10], 10000)
	tiff, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tiff.IFD0(); err == nil || !errors.Is(err, ErrMalformedIFD) {
		t.Errorf("expected ErrMalformedIFD, got %v", err)
	}
}

func TestIFDWithEntries_ReadsAsciiTag(t *testing.T) {
	// 1 entry: DateTimeOriginal (ASCII, 20 bytes)
	// Layout:
	//   [0-7]    header
	//   [8-9]    count = 1
	//   [10-21]  entry: tag=0x9003 type=2 count=20 valueOffset=22
	//   [22-27]  next IFD offset (after entries)? actually next is 4 bytes AT [22-25]
	// Wait, IFD entries are 12 bytes, then 4-byte next IFD offset.
	// base = 10 (after count), entry at [10-21], next = [22-25]
	// external value blob: start at 26
	dateStr := "2025:03:14 12:34:56\x00"
	data := make([]byte, 100)
	copy(data, []byte{'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00})
	binary.LittleEndian.PutUint16(data[8:10], 1)                              // count
	binary.LittleEndian.PutUint16(data[10:12], TagDateTimeOriginal)            // tag
	binary.LittleEndian.PutUint16(data[12:14], 2)                             // type=ASCII
	binary.LittleEndian.PutUint32(data[14:18], uint32(len(dateStr)))          // count=20
	binary.LittleEndian.PutUint32(data[18:22], 26)                            // valueOffset
	// [22-25] next IFD = 0 (leave zero)
	copy(data[26:], []byte(dateStr))

	tiff, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := tiff.IFD0()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := entries[TagDateTimeOriginal]
	if !ok {
		t.Fatal("DateTimeOriginal tag not found")
	}
	got, _ := ParseASCIIField(e)
	if got != "2025:03:14 12:34:56" {
		t.Errorf("got %q want %q", got, "2025:03:14 12:34:56")
	}
}

func TestExifIFD_FollowsPointer(t *testing.T) {
	// IFD0 with 0x8769 → SubIFD at some offset, SubIFD contains DateTimeOriginal.
	dateStr := "2025:03:14 12:34:56\x00"
	data := make([]byte, 200)
	copy(data, []byte{'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00})

	// IFD0: 1 entry = 0x8769 LONG count=1 value=subIFDOffset
	subIFDOffset := uint32(30)
	binary.LittleEndian.PutUint16(data[8:10], 1)
	binary.LittleEndian.PutUint16(data[10:12], tagExifIFDPointer)
	binary.LittleEndian.PutUint16(data[12:14], 4) // LONG
	binary.LittleEndian.PutUint32(data[14:18], 1) // count
	binary.LittleEndian.PutUint32(data[18:22], subIFDOffset)
	// next IFD at 22-25 = 0

	// SubIFD @ 30
	binary.LittleEndian.PutUint16(data[30:32], 1)                        // count
	binary.LittleEndian.PutUint16(data[32:34], TagDateTimeOriginal)      // tag
	binary.LittleEndian.PutUint16(data[34:36], 2)                        // type=ASCII
	binary.LittleEndian.PutUint32(data[36:40], uint32(len(dateStr)))     // count=20
	binary.LittleEndian.PutUint32(data[40:44], 50)                       // valueOffset
	// next IFD at 44-47 = 0
	copy(data[50:], []byte(dateStr))

	tiff, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	exifIFD, err := tiff.ExifIFD()
	if err != nil {
		t.Fatalf("ExifIFD: %v", err)
	}
	e, ok := exifIFD[TagDateTimeOriginal]
	if !ok {
		t.Fatal("expected DateTimeOriginal in SubIFD")
	}
	got, _ := ParseASCIIField(e)
	if got != "2025:03:14 12:34:56" {
		t.Errorf("got %q", got)
	}
}

func TestExifIFD_MissingPointer(t *testing.T) {
	// IFD0 with 0 entries → no ExifIFD pointer.
	data := []byte{
		'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00,
		0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}
	tiff, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tiff.ExifIFD(); !errors.Is(err, ErrNoExifIFD) {
		t.Errorf("expected ErrNoExifIFD, got %v", err)
	}
}
