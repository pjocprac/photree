package importer

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/pjocprac/photree/internal/cli"
)

// BenchmarkRun1000Files verifies SC-001: 1000 files を 1 秒未満 (>= 1000 files/sec)。
// 合成 JPEG (EXIF DateTimeOriginal 付き) を t.TempDir に生成して pipeline を測る。
// ローカル SSD 想定。`go test -bench=. -benchtime=1x` で 1 回だけ回して確認できる。
func BenchmarkRun1000Files(b *testing.B) {
	const n = 1000
	src := b.TempDir()
	dst := b.TempDir()
	prepareFiles(b, src, n)

	cfg := RunConfig{
		Source: src,
		Target: dst,
		Jobs:   runtime.NumCPU(),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// 各反復ごとに target を空にして source を再構築する
		b.StopTimer()
		if i > 0 {
			_ = os.RemoveAll(dst)
			_ = os.MkdirAll(dst, 0755)
			_ = os.RemoveAll(src)
			_ = os.MkdirAll(src, 0755)
			prepareFiles(b, src, n)
		}
		b.StartTimer()

		var stdout, stderr bytes.Buffer
		out := cli.NewWithWriters(&stdout, &stderr)
		summary, err := Run(context.Background(), cfg, out)
		if err != nil {
			b.Fatalf("Run: %v (stderr=%s)", err, stderr.String())
		}
		if summary.Moved != n {
			b.Fatalf("moved=%d want %d", summary.Moved, n)
		}
	}
}

// prepareFiles は src に小さな合成 JPEG を n 個作る。
// 各ファイルは別の日付に分散させ (365 日周回)、日付フォルダが増えるケースを模す。
func prepareFiles(b *testing.B, src string, n int) {
	b.Helper()
	tiff := buildTinyTIFF()
	for i := 0; i < n; i++ {
		year := 2020 + (i % 5)
		month := 1 + (i % 12)
		day := 1 + (i % 28)
		jpeg := buildJPEGWithExif(tiff, year, month, day)
		name := fmt.Sprintf("IMG_%04d.jpg", i)
		if err := os.WriteFile(filepath.Join(src, name), jpeg, 0644); err != nil {
			b.Fatal(err)
		}
	}
}

func buildTinyTIFF() []byte {
	// 最小の TIFF: II, 0x002A, IFD0 offset=8, count=0, next=0
	return []byte{'I', 'I', 0x2A, 0x00, 0x08, 0, 0, 0, 0, 0, 0, 0, 0, 0}
}

func buildJPEGWithExif(tiff []byte, year, month, day int) []byte {
	dateStr := fmt.Sprintf("%04d:%02d:%02d 12:00:00\x00", year, month, day)
	customTiff := make([]byte, 64+len(dateStr))
	copy(customTiff[0:2], "II")
	binary.LittleEndian.PutUint16(customTiff[2:4], 0x002A)
	binary.LittleEndian.PutUint32(customTiff[4:8], 8)

	// IFD0: 1 entry = Exif SubIFD pointer (0x8769), LONG, count=1, value = subIFDOffset
	binary.LittleEndian.PutUint16(customTiff[8:10], 1)
	binary.LittleEndian.PutUint16(customTiff[10:12], 0x8769)
	binary.LittleEndian.PutUint16(customTiff[12:14], 4)
	binary.LittleEndian.PutUint32(customTiff[14:18], 1)
	binary.LittleEndian.PutUint32(customTiff[18:22], 26)

	// SubIFD @ 26: 1 entry = DateTimeOriginal (0x9003), ASCII
	binary.LittleEndian.PutUint16(customTiff[26:28], 1)
	binary.LittleEndian.PutUint16(customTiff[28:30], 0x9003)
	binary.LittleEndian.PutUint16(customTiff[30:32], 2)
	binary.LittleEndian.PutUint32(customTiff[32:36], uint32(len(dateStr)))
	binary.LittleEndian.PutUint32(customTiff[36:40], 44)
	copy(customTiff[44:], []byte(dateStr))

	// Wrap in JPEG
	var buf bytes.Buffer
	buf.Write([]byte{0xFF, 0xD8})
	buf.Write([]byte{0xFF, 0xE1})
	payload := append([]byte("Exif\x00\x00"), customTiff...)
	binary.Write(&buf, binary.BigEndian, uint16(2+len(payload)))
	buf.Write(payload)
	buf.Write([]byte{0xFF, 0xDA, 0x00, 0x02, 0xFF, 0xD9})
	return buf.Bytes()
}
