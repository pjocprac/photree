// Package mover はファイルの移動・衝突処理・ハッシュ比較を提供する。
package mover

import (
	"fmt"
	"path/filepath"
	"time"
)

// Granularity は宛先ディレクトリの粒度 (FR-041)。
//
//	GranularityDay:   <target>/YYYY/YYYY-MM-DD/<file>  (既定)
//	GranularityMonth: <target>/YYYY/YYYY-MM/<file>
//	GranularityYear:  <target>/YYYY/<file>
type Granularity int

const (
	GranularityDay Granularity = iota
	GranularityMonth
	GranularityYear
)

// ParseGranularity は "day"/"month"/"year"/"" を Granularity にする。
// 空文字列は GranularityDay (既定)。
func ParseGranularity(s string) (Granularity, error) {
	switch s {
	case "", "day":
		return GranularityDay, nil
	case "month":
		return GranularityMonth, nil
	case "year":
		return GranularityYear, nil
	default:
		return 0, fmt.Errorf("unknown granularity %q", s)
	}
}

// DestinationSlot は target 配下の目指す場所 (FR-011)。
// Day が空文字列のときは YYYY 層のみ使う (GranularityYear)。
type DestinationSlot struct {
	TargetRoot string
	Year       string // "2025"
	Day        string // "2025-03-14" or "2025-03" or "" (year-only)
	Filename   string
}

// BuildSlot は date・filename と粒度から DestinationSlot を組み立てる。
// date はローカル TZ で解釈された値を想定。
func BuildSlot(targetRoot string, date time.Time, filename string, gran Granularity) DestinationSlot {
	slot := DestinationSlot{
		TargetRoot: targetRoot,
		Year:       fmt.Sprintf("%04d", date.Year()),
		Filename:   filename,
	}
	switch gran {
	case GranularityYear:
		slot.Day = ""
	case GranularityMonth:
		slot.Day = date.Format("2006-01")
	default:
		slot.Day = date.Format("2006-01-02")
	}
	return slot
}

// DirPath は target 配下のディレクトリパス (絶対)。
func (s DestinationSlot) DirPath() string {
	if s.Day == "" {
		return filepath.Join(s.TargetRoot, s.Year)
	}
	return filepath.Join(s.TargetRoot, s.Year, s.Day)
}

// FullPath は最終ファイルパス (絶対)。
func (s DestinationSlot) FullPath() string {
	return filepath.Join(s.DirPath(), s.Filename)
}

// RelativeDir は target 相対のディレクトリ部。出力行に使う。
func (s DestinationSlot) RelativeDir() string {
	if s.Day == "" {
		return s.Year
	}
	return filepath.Join(s.Year, s.Day)
}

// RelativePath は target 相対のフルパス。出力行に使う。
func (s DestinationSlot) RelativePath() string {
	if s.Day == "" {
		return filepath.Join(s.Year, s.Filename)
	}
	return filepath.Join(s.Year, s.Day, s.Filename)
}

// WithFilename は Filename だけ差し替えた slot を返す (衝突時のサフィックスリネーム用)。
func (s DestinationSlot) WithFilename(name string) DestinationSlot {
	out := s
	out.Filename = name
	return out
}
