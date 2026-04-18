package quicktime

import (
	"encoding/binary"
	"time"
)

// mvhdEpochOffset は 1904-01-01 UTC から 1970-01-01 UTC までの秒数。
// QuickTime/MP4 は 1904 基点、Unix は 1970 基点なのでこの差分を引く。
const mvhdEpochOffset = 2082844800

// ParseMvhdCreationTime は mvhd ボディから creation_time を time.Time (UTC) で返す。
// version 0: 32bit 秒、version 1: 64bit 秒。値が 0 のときは ok=false (多くのファイルで未設定)。
func ParseMvhdCreationTime(body []byte) (time.Time, bool) {
	if len(body) < 4 {
		return time.Time{}, false
	}
	version := body[0]
	pos := 4 // skip FullBox header (version + flags)

	var creation uint64
	switch version {
	case 1:
		if pos+8 > len(body) {
			return time.Time{}, false
		}
		creation = binary.BigEndian.Uint64(body[pos : pos+8])
	default: // v0
		if pos+4 > len(body) {
			return time.Time{}, false
		}
		creation = uint64(binary.BigEndian.Uint32(body[pos : pos+4]))
	}

	if creation == 0 {
		return time.Time{}, false
	}
	unixSec := int64(creation) - mvhdEpochOffset
	return time.Unix(unixSec, 0).UTC(), true
}
