package quicktime

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func buildBox(typ string, body []byte) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.BigEndian, uint32(8+len(body)))
	buf.WriteString(typ)
	buf.Write(body)
	return buf.Bytes()
}

func buildFullBox(typ string, version byte, inner []byte) []byte {
	body := make([]byte, 4+len(inner))
	body[0] = version
	copy(body[4:], inner)
	return buildBox(typ, body)
}

func TestLocateMoov_BoxWalk(t *testing.T) {
	ftyp := buildBox("ftyp", []byte("qt  \x00\x00\x00\x00qt  "))
	moov := buildBox("moov", []byte("moov-body"))
	data := append(append([]byte{}, ftyp...), moov...)

	body, ok := locateMoov(data)
	if !ok {
		t.Fatal("expected to find moov via box walk")
	}
	if string(body) != "moov-body" {
		t.Errorf("body: %q", body)
	}
}

func TestLocateMoov_TailSubstringSearch(t *testing.T) {
	moov := buildBox("moov", []byte("tail-moov-body"))
	// buf が途中から始まるケース (mdat を前に食い込ませる)
	garbage := []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x00, 0x00, 0x00, 0x08}
	buf := append(garbage, moov...)

	body, ok := locateMoov(buf)
	if !ok {
		t.Fatal("expected to find moov via substring search")
	}
	if string(body) != "tail-moov-body" {
		t.Errorf("body: %q", body)
	}
}

func TestParseMvhdCreationTime_V0(t *testing.T) {
	// creation_time = 1904 origin seconds for 2025-03-14 12:34:56 UTC
	wantUnix := time.Date(2025, 3, 14, 12, 34, 56, 0, time.UTC).Unix()
	raw := uint32(wantUnix + mvhdEpochOffset)
	inner := make([]byte, 4+4) // version/flags + creation_time (4 bytes v0)
	// 実は mvhd v0 body は:
	//  version(1) + flags(3) + creation_time(4) + modification_time(4) + timescale(4)
	//  + duration(4) + rate(4) + volume(2) + reserved(10) + matrix(36) + pre_defined(24) + next_track_ID(4)
	// ここでは ParseMvhdCreationTime が先頭の creation_time だけを見るので最小限で OK。
	binary.BigEndian.PutUint32(inner[4:8], raw)

	got, ok := ParseMvhdCreationTime(inner)
	if !ok {
		t.Fatal("expected ok")
	}
	if got.Unix() != wantUnix {
		t.Errorf("time: got %v (unix=%d) want unix=%d", got, got.Unix(), wantUnix)
	}
}

func TestParseMvhdCreationTime_Zero(t *testing.T) {
	inner := make([]byte, 8)
	// version=0, creation_time=0
	if _, ok := ParseMvhdCreationTime(inner); ok {
		t.Error("expected not ok for creation_time=0")
	}
}

func TestParseQTDate(t *testing.T) {
	cases := []string{
		"2025-04-01T12:34:56+0900",
		"2025-04-01T12:34:56+09:00",
		"2025-04-01T12:34:56Z",
	}
	for _, s := range cases {
		if _, err := parseQTDate(s); err != nil {
			t.Errorf("parseQTDate(%q): %v", s, err)
		}
	}
	if _, err := parseQTDate("not a date"); err == nil {
		t.Error("expected error on bogus input")
	}
}

func TestParseCreationDate_FromIlst(t *testing.T) {
	// moov/meta(QT形式、FullBox なし)/ilst/©day/data/ payload
	dateStr := "2025-04-01T12:34:56+0900"
	// data box: type_indicator(4) + locale(4) + payload
	dataBody := make([]byte, 8+len(dateStr))
	binary.BigEndian.PutUint32(dataBody[0:4], 1) // type=1 (UTF-8)
	copy(dataBody[8:], []byte(dateStr))
	data := buildBox("data", dataBody)

	dayBody := data
	day := buildBox(string(dayType), dayBody)

	ilst := buildBox("ilst", day)
	meta := buildBox("meta", ilst) // QT 形式: FullBox なし
	moov := meta                    // 検索対象は moov 直下だがテストでは moov body を渡すので meta を直接

	t2, ok := ParseCreationDate(moov)
	if !ok {
		t.Fatal("expected ok")
	}
	if t2.Year() != 2025 || t2.Month() != time.April || t2.Day() != 1 {
		t.Errorf("unexpected: %v", t2)
	}
}

func TestExtractCreationTime_E2E(t *testing.T) {
	// Build a real-ish file with ftyp + moov(mvhd + meta/ilst/©day).
	dateStr := "2025-04-01T12:34:56+0900"
	dataBody := make([]byte, 8+len(dateStr))
	binary.BigEndian.PutUint32(dataBody[0:4], 1)
	copy(dataBody[8:], []byte(dateStr))
	day := buildBox(string(dayType), buildBox("data", dataBody))
	ilst := buildBox("ilst", day)
	meta := buildBox("meta", ilst)

	// mvhd v0 with some creation_time (as fallback backup)
	mvhdInner := make([]byte, 100)
	// creation_time = 1904 epoch 시점 for 2024-01-01 UTC
	binary.BigEndian.PutUint32(mvhdInner[4:8], uint32(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix()+mvhdEpochOffset))
	mvhd := buildFullBox("mvhd", 0, mvhdInner)

	moovBody := append(mvhd, meta...)
	moov := buildBox("moov", moovBody)
	ftyp := buildBox("ftyp", []byte("qt  \x00\x00\x00\x00qt  "))

	data := append(ftyp, moov...)

	tmp := filepath.Join(t.TempDir(), "test.mov")
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, _ := f.Stat()

	tt, source, err := ExtractCreationTime(f, info.Size())
	if err != nil {
		t.Fatalf("ExtractCreationTime: %v", err)
	}
	if source != "com.apple.quicktime.creationdate" {
		t.Errorf("source: got %q want com.apple.quicktime.creationdate (ilst should win over mvhd)", source)
	}
	// ilst side = 2025-04-01
	if tt.Year() != 2025 {
		t.Errorf("year: got %d", tt.Year())
	}
}
