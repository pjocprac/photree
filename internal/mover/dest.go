// Package mover はファイルの移動・衝突処理・ハッシュ比較を提供する。
// US1 では os.Rename + 跨 FS copy の基本機能のみ、
// US3 で CollisionResolver / SHA-256 比較を追加する。
package mover

import (
	"fmt"
	"path/filepath"
	"time"
)

// DestinationSlot は target 配下の目指す場所 (FR-011)。
type DestinationSlot struct {
	TargetRoot string
	Year       string // "2025"
	Day        string // "2025-03-14"
	Filename   string
}

// BuildSlot は date と filename から DestinationSlot を組み立てる。
// date はローカル TZ で解釈された値を想定。
func BuildSlot(targetRoot string, date time.Time, filename string) DestinationSlot {
	return DestinationSlot{
		TargetRoot: targetRoot,
		Year:       fmt.Sprintf("%04d", date.Year()),
		Day:        date.Format("2006-01-02"),
		Filename:   filename,
	}
}

// DirPath は target 配下のディレクトリパス (absolute)。
func (s DestinationSlot) DirPath() string {
	return filepath.Join(s.TargetRoot, s.Year, s.Day)
}

// FullPath は最終ファイルパス (absolute)。
func (s DestinationSlot) FullPath() string {
	return filepath.Join(s.DirPath(), s.Filename)
}

// RelativeDir は target 相対のディレクトリ部 ("YYYY/YYYY-MM-DD")。出力行に使う。
func (s DestinationSlot) RelativeDir() string {
	return filepath.Join(s.Year, s.Day)
}

// RelativePath は target 相対のフルパス ("YYYY/YYYY-MM-DD/filename")。出力行に使う。
func (s DestinationSlot) RelativePath() string {
	return filepath.Join(s.Year, s.Day, s.Filename)
}

// WithFilename は Filename だけ差し替えた slot を返す (衝突時のサフィックスリネーム用)。
func (s DestinationSlot) WithFilename(name string) DestinationSlot {
	out := s
	out.Filename = name
	return out
}
