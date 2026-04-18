// Package capturedate は FR-005 の優先順位チェーンで撮影日時を決定する。
package capturedate

import "time"

// IsValid は FR-006 の範囲チェック: 1970-01-01 以降 かつ 現在時刻 + 24h 以前。
func IsValid(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	minT := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	maxT := time.Now().Add(24 * time.Hour)
	return !t.Before(minT) && !t.After(maxT)
}
