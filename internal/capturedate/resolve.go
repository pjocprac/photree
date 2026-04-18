package capturedate

import (
	"io"
	"os"
	"time"

	"github.com/pjocprac/photree/internal/exif"
	"github.com/pjocprac/photree/internal/heif"
	"github.com/pjocprac/photree/internal/jpeg"
	"github.com/pjocprac/photree/internal/pngexif"
	"github.com/pjocprac/photree/internal/quicktime"
	"github.com/pjocprac/photree/internal/scanner"
	"github.com/pjocprac/photree/internal/webp"
)

// Source は FR-005 の優先順位チェーンのどの段階で日付を取得したかを示す。
type Source int

const (
	SourceSubSecDateTimeOriginal Source = iota + 1
	SourceDateTimeOriginal
	SourceQTCreationDate
	SourceMvhd
	SourceCreateDate
	SourceMtime
)

// String は verbose 出力用の人間可読名。
func (s Source) String() string {
	switch s {
	case SourceSubSecDateTimeOriginal:
		return "SubSecDateTimeOriginal"
	case SourceDateTimeOriginal:
		return "DateTimeOriginal"
	case SourceQTCreationDate:
		return "com.apple.quicktime.creationdate"
	case SourceMvhd:
		return "mvhd"
	case SourceCreateDate:
		return "CreateDate"
	case SourceMtime:
		return "mtime"
	default:
		return "unknown"
	}
}

// Result は解決された撮影日時とその根拠。
type Result struct {
	Time   time.Time
	Source Source
}

// Resolve は MediaFile の撮影日時を FR-005 の優先順位で解決する。
// 最終フォールバックは mtime なので通常エラーは返さない。
// 拡張子で対応パーサをディスパッチし、valid な日付が出た時点で return する。
func Resolve(mf *scanner.MediaFile) Result {
	switch mf.Ext {
	case ".jpg", ".jpeg":
		if r, ok := resolveFromJPEG(mf.SourcePath); ok {
			return r
		}
	case ".heic", ".heif", ".avif":
		// FR-045: AVIF は HEIC/HEIF と同じ ISO BMFF 構造。
		if r, ok := resolveFromHEIF(mf.SourcePath); ok {
			return r
		}
	case ".mp4", ".mov", ".m4v":
		if r, ok := resolveFromQT(mf.SourcePath); ok {
			return r
		}
	case ".png":
		if r, ok := resolveFromPNG(mf.SourcePath); ok {
			return r
		}
	case ".cr2", ".nef", ".arw", ".dng", ".orf", ".rw2":
		// FR-044: TIFF ベース RAW は exif.Parse をそのまま流用。
		if r, ok := resolveFromTIFFRaw(mf.SourcePath); ok {
			return r
		}
	case ".raf":
		// FR-044: Fujifilm RAF は専用ヘッダから埋め込み JPEG を探す。
		if r, ok := resolveFromRAF(mf.SourcePath); ok {
			return r
		}
	case ".cr3":
		// FR-044: Canon CR3 は ISO BMFF なので heif パーサを流用。
		if r, ok := resolveFromCR3(mf.SourcePath); ok {
			return r
		}
	case ".webp":
		// FR-045: WebP の RIFF コンテナから EXIF チャンクを抽出。
		if r, ok := resolveFromWebP(mf.SourcePath); ok {
			return r
		}
	}
	// 最終フォールバック: mtime (FR-005 #6)
	return Result{Time: mf.ModTime, Source: SourceMtime}
}

// resolveFromEXIF は EXIF TIFF ブロックから撮影日時を抽出する。
// 優先: SubSecDateTimeOriginal / DateTimeOriginal (FR-005 #1, #2)
// 次点: CreateDate (FR-005 #5)
// どれも取れなければ ok=false。
func resolveFromEXIF(tiffBytes []byte) (Result, bool) {
	t, err := exif.Parse(tiffBytes)
	if err != nil {
		return Result{}, false
	}
	exifIFD, err := t.ExifIFD()
	if err != nil {
		return Result{}, false
	}
	if ts, src, ok := exif.ExtractCaptureTime(exifIFD); ok && IsValid(ts) {
		switch src {
		case exif.DateSourceSubSecDateTimeOriginal:
			return Result{Time: ts, Source: SourceSubSecDateTimeOriginal}, true
		case exif.DateSourceDateTimeOriginal:
			return Result{Time: ts, Source: SourceDateTimeOriginal}, true
		}
	}
	if ts, ok := exif.ExtractCreateDate(exifIFD); ok && IsValid(ts) {
		return Result{Time: ts, Source: SourceCreateDate}, true
	}
	return Result{}, false
}

func resolveFromJPEG(path string) (Result, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Result{}, false
	}
	defer f.Close()
	tiff, err := jpeg.ExtractEXIF(f)
	if err != nil {
		return Result{}, false
	}
	return resolveFromEXIF(tiff)
}

func resolveFromHEIF(path string) (Result, bool) {
	buf, err := readPrefix(path, heif.MaxScanBytes)
	if err != nil {
		return Result{}, false
	}
	tiff, err := heif.ExtractEXIF(buf)
	if err != nil {
		return Result{}, false
	}
	return resolveFromEXIF(tiff)
}

func resolveFromQT(path string) (Result, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Result{}, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Result{}, false
	}
	ts, src, err := quicktime.ExtractCreationTime(f, info.Size())
	if err != nil || !IsValid(ts) {
		return Result{}, false
	}
	switch src {
	case "com.apple.quicktime.creationdate":
		return Result{Time: ts, Source: SourceQTCreationDate}, true
	case "mvhd":
		return Result{Time: ts, Source: SourceMvhd}, true
	}
	return Result{}, false
}

func resolveFromPNG(path string) (Result, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Result{}, false
	}
	defer f.Close()
	tiff, err := pngexif.ExtractEXIF(f)
	if err != nil {
		return Result{}, false
	}
	return resolveFromEXIF(tiff)
}

func resolveFromWebP(path string) (Result, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Result{}, false
	}
	defer f.Close()
	tiff, err := webp.ExtractEXIF(f)
	if err != nil {
		return Result{}, false
	}
	return resolveFromEXIF(tiff)
}

func readPrefix(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, n)
	m, err := io.ReadFull(f, buf)
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		return buf[:m], nil
	}
	if err != nil {
		return nil, err
	}
	return buf[:m], nil
}
