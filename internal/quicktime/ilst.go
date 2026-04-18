package quicktime

import (
	"bytes"
	"fmt"
	"os"
	"time"
)

// ©day タイプコード: 0xA9 + "day"
var dayType = []byte{0xA9, 'd', 'a', 'y'}

// ParseCreationDate は moov ボディから moov/meta/ilst/©day/data の payload を取り出し、
// ISO-8601 的な文字列をパースして time.Time を返す。
func ParseCreationDate(moovBody []byte) (time.Time, bool) {
	metaBody, ok := findChild(moovBody, "meta")
	if !ok {
		return time.Time{}, false
	}
	// QuickTime の meta は FullBox ではない (0 バイト version/flags なし)。
	// ISO BMFF の meta (HEIF 等) では FullBox (4 バイト先行)。
	// 両対応のため、まず FullBox なしで ilst を探し、見つからなければ 4 バイトスキップして再探索。
	ilstBody, ok := findChild(metaBody, "ilst")
	if !ok && len(metaBody) >= 4 {
		ilstBody, ok = findChild(metaBody[4:], "ilst")
	}
	if !ok {
		return time.Time{}, false
	}

	// ilst 内で ©day を探す。
	pos := 0
	for pos < len(ilstBody) {
		h, next, err := readBoxHeader(ilstBody, pos)
		if err != nil {
			return time.Time{}, false
		}
		if bytes.Equal(h.Type[:], dayType) {
			inner := ilstBody[pos+h.HdrSize : next]
			dataBody, ok := findChild(inner, "data")
			if !ok || len(dataBody) < 8 {
				return time.Time{}, false
			}
			// data box: 4 bytes type_indicator + 4 bytes locale + payload
			payload := bytes.TrimRight(dataBody[8:], "\x00 ")
			t, err := parseQTDate(string(payload))
			if err != nil {
				return time.Time{}, false
			}
			return t, true
		}
		pos = next
	}
	return time.Time{}, false
}

// parseQTDate は Apple の書き込む幾つかの ISO-8601 変種を順番に試す。
func parseQTDate(s string) (time.Time, error) {
	layouts := []string{
		"2006-01-02T15:04:05-0700", // Apple 標準 "2025-04-01T12:34:56+0900"
		time.RFC3339,               // "2025-04-01T12:34:56+09:00" (コロン付き)
		"2006-01-02T15:04:05",      // オフセットなし (UTC として扱われる)
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized QT date: %q", s)
}

// ExtractCreationTime は QuickTime/MP4 ファイルから撮影日時を抽出する。
// 優先順位: ilst ©day → mvhd。ロケールは Local() に変換して返す。
// source: "com.apple.quicktime.creationdate" または "mvhd"。
func ExtractCreationTime(f *os.File, fileSize int64) (time.Time, string, error) {
	moov, err := readMoov(f, fileSize)
	if err != nil {
		return time.Time{}, "", err
	}
	if t, ok := ParseCreationDate(moov); ok {
		return t.Local(), "com.apple.quicktime.creationdate", nil
	}
	if mvhdBody, ok := findChild(moov, "mvhd"); ok {
		if t, ok := ParseMvhdCreationTime(mvhdBody); ok {
			return t.Local(), "mvhd", nil
		}
	}
	return time.Time{}, "", ErrNoMoov
}
