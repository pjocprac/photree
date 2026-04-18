package exif

import (
	"fmt"
	"strings"
	"time"
)

// FR-005 #1/#2/#5 で参照する Exif タグ。
const (
	TagDateTimeOriginal   uint16 = 0x9003
	TagCreateDate         uint16 = 0x9004
	TagSubSecTimeOriginal uint16 = 0x9291
	TagOffsetTimeOriginal uint16 = 0x9011
)

// DateSource は撮影日時がどのタグ由来かを示す。capturedate 側で Source enum へマップする。
type DateSource int

const (
	DateSourceNone DateSource = iota
	DateSourceSubSecDateTimeOriginal
	DateSourceDateTimeOriginal
	DateSourceCreateDate
)

// ParseASCIIField は ASCII タグ (type=2) の値を末尾 NUL/空白を落として返す。
// type 不一致なら ok=false。
func ParseASCIIField(e Entry) (string, bool) {
	if e.Type != 2 {
		return "", false
	}
	s := strings.TrimRight(string(e.Raw), "\x00 ")
	return s, true
}

// ParseDateTime は EXIF の datetime 文字列 ("YYYY:MM:DD HH:MM:SS") を time.Time にする。
//   - subSec が非空なら ".<subSec>" を付けて秒以下を乗せる。
//   - offset が非空なら "+09:00" のようなゾーンオフセットを適用し、Local() に変換して返す。
//   - offset が空ならローカル TZ として解釈する。
func ParseDateTime(dt, subSec, offset string) (time.Time, error) {
	dt = strings.TrimSpace(dt)
	if dt == "" {
		return time.Time{}, fmt.Errorf("empty datetime")
	}

	// subSec を数字のみ (最大 9 桁) に正規化。
	subSec = strings.TrimSpace(subSec)
	if subSec != "" {
		out := make([]byte, 0, len(subSec))
		for i := 0; i < len(subSec); i++ {
			if c := subSec[i]; c >= '0' && c <= '9' {
				out = append(out, c)
			}
		}
		if len(out) > 9 {
			out = out[:9]
		}
		subSec = string(out)
	}

	layout := "2006:01:02 15:04:05"
	composed := dt
	if subSec != "" {
		layout += ".999999999"
		composed += "." + subSec
	}
	offset = strings.TrimSpace(offset)
	if offset != "" {
		layout += "-07:00"
		composed += offset
		t, err := time.Parse(layout, composed)
		if err != nil {
			return time.Time{}, err
		}
		return t.Local(), nil
	}
	t, err := time.ParseInLocation(layout, composed, time.Local)
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}

// ExtractCaptureTime は Exif IFD から撮影日時を抽出する。
// 優先: DateTimeOriginal (+ SubSec/Offset があれば SubSecDateTimeOriginal として扱う)。
// 無ければ (time.Time{}, DateSourceNone, false) を返す。
func ExtractCaptureTime(exifIFD map[uint16]Entry) (time.Time, DateSource, bool) {
	dtoEntry, has := exifIFD[TagDateTimeOriginal]
	if !has {
		return time.Time{}, DateSourceNone, false
	}
	dto, ok := ParseASCIIField(dtoEntry)
	if !ok || dto == "" {
		return time.Time{}, DateSourceNone, false
	}

	subSec, _ := asciiOf(exifIFD, TagSubSecTimeOriginal)
	offset, _ := asciiOf(exifIFD, TagOffsetTimeOriginal)

	t, err := ParseDateTime(dto, subSec, offset)
	if err != nil {
		return time.Time{}, DateSourceNone, false
	}
	if subSec != "" || offset != "" {
		return t, DateSourceSubSecDateTimeOriginal, true
	}
	return t, DateSourceDateTimeOriginal, true
}

// ExtractCreateDate は Exif IFD から CreateDate (0x9004) を取り出す。
// FR-005 の第 5 段階フォールバック。
func ExtractCreateDate(exifIFD map[uint16]Entry) (time.Time, bool) {
	s, ok := asciiOf(exifIFD, TagCreateDate)
	if !ok || s == "" {
		return time.Time{}, false
	}
	t, err := ParseDateTime(s, "", "")
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func asciiOf(ifd map[uint16]Entry, tag uint16) (string, bool) {
	e, ok := ifd[tag]
	if !ok {
		return "", false
	}
	return ParseASCIIField(e)
}
