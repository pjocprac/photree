package capturedate

import (
	"encoding/binary"
	"io"
	"os"

	"github.com/pjocprac/photree/internal/heif"
	"github.com/pjocprac/photree/internal/jpeg"
)

// resolveFromTIFFRaw は TIFF ベース RAW (CR2/NEF/ARW/DNG/ORF/RW2) を扱う (FR-044)。
// これらは先頭が通常の TIFF ヘッダ (II*\0 or MM\0*) なので、既存の EXIF パーサを
// そのまま流用できる。先頭 512KB の範囲に IFD0/ExifIFD が収まっていれば取れる。
func resolveFromTIFFRaw(path string) (Result, bool) {
	buf, err := readPrefix(path, rawMaxScanBytes)
	if err != nil {
		return Result{}, false
	}
	return resolveFromEXIF(buf)
}

// rawMaxScanBytes は RAW のヘッダ読み上限 (FR-009)。
// JPEG/HEIC と同じ 512KB。TIFF ベース RAW の IFD は通常先頭近くに集まる。
const rawMaxScanBytes = 512 * 1024

// resolveFromRAF は Fujifilm RAF を扱う (FR-044)。
// ヘッダ構造 (前半):
//
//	0x00: "FUJIFILMCCD-RAW " (15 バイト + 空白埋め 1)
//	0x10: camera_version_id (4 バイト)
//	0x14: camera_id (8 バイト)
//	0x1C: camera_description (32 バイト)
//	0x3C: version_id (4 バイト)
//	0x54: jpeg_offset (big-endian 4 バイト) — 埋め込み JPEG の先頭
//	0x58: jpeg_length (big-endian 4 バイト)
//
// 埋め込み JPEG には EXIF が入っているので、jpeg.ExtractEXIF を使う。
func resolveFromRAF(path string) (Result, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Result{}, false
	}
	defer f.Close()

	var header [0x5C]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return Result{}, false
	}
	if string(header[0:15]) != "FUJIFILMCCD-RAW" {
		return Result{}, false
	}
	jpegOffset := binary.BigEndian.Uint32(header[0x54:0x58])
	if jpegOffset == 0 {
		return Result{}, false
	}
	if _, err := f.Seek(int64(jpegOffset), io.SeekStart); err != nil {
		return Result{}, false
	}
	tiff, err := jpeg.ExtractEXIF(f)
	if err != nil {
		return Result{}, false
	}
	return resolveFromEXIF(tiff)
}

// resolveFromCR3 は Canon CR3 を扱う (FR-044)。
// CR3 は ISO BMFF ベース (Canon 独自ブランド `crx `) なので、
// 基本的に HEIF の meta/iinf/iloc 構造をそのまま流用できる。
func resolveFromCR3(path string) (Result, bool) {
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
