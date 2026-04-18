package scanner

import (
	"path/filepath"
	"testing"
)

func TestPairLivePhotos_HEICAndMOVPaired(t *testing.T) {
	files := []*MediaFile{
		mkFile("/src/IMG_1234.HEIC"),
		mkFile("/src/IMG_1234.MOV"),
	}
	PairLivePhotos(files)
	mov := files[1]
	if mov.Pair == nil {
		t.Fatal("MOV should have Pair set")
	}
	if mov.Pair.Name() != "IMG_1234.HEIC" {
		t.Errorf("pair: got %q", mov.Pair.Name())
	}
}

func TestPairLivePhotos_JPGAndMOVPaired(t *testing.T) {
	files := []*MediaFile{
		mkFile("/src/IMG_5555.jpg"),
		mkFile("/src/IMG_5555.mov"),
	}
	PairLivePhotos(files)
	if files[1].Pair == nil {
		t.Errorf("jpg/mov pair should be set")
	}
}

func TestPairLivePhotos_StandaloneMOVUnpaired(t *testing.T) {
	// 同ステム画像がない MOV は単独動画 → Pair = nil のまま
	files := []*MediaFile{
		mkFile("/src/movie.mov"),
	}
	PairLivePhotos(files)
	if files[0].Pair != nil {
		t.Errorf("standalone MOV should not be paired, got Pair=%q", files[0].Pair.Name())
	}
}

func TestPairLivePhotos_CaseInsensitiveStem(t *testing.T) {
	files := []*MediaFile{
		mkFile("/src/IMG_9999.HEIC"),
		mkFile("/src/img_9999.mov"),
	}
	PairLivePhotos(files)
	if files[1].Pair == nil {
		t.Errorf("case-insensitive stem pair failed")
	}
}

func TestPairLivePhotos_SameDirectoryOnly(t *testing.T) {
	// 別サブディレクトリの画像とはペアにならない (FR-042)
	files := []*MediaFile{
		mkFile("/src/sub1/IMG.HEIC"),
		mkFile("/src/sub2/IMG.MOV"),
	}
	PairLivePhotos(files)
	if files[1].Pair != nil {
		t.Errorf("cross-directory pairing should not happen")
	}
}

func TestPairLivePhotos_MultipleImageCandidates(t *testing.T) {
	// 同ステムで拡張子違いの画像が複数 → 先に出現したものを採用
	files := []*MediaFile{
		mkFile("/src/IMG.jpg"),
		mkFile("/src/IMG.HEIC"),
		mkFile("/src/IMG.MOV"),
	}
	PairLivePhotos(files)
	if files[2].Pair == nil {
		t.Fatal("expected pair")
	}
	// jpg が先に index に入っているので jpg が採用される
	if filepath.Base(files[2].Pair.SourcePath) != "IMG.jpg" {
		t.Errorf("first-found image: got %q", files[2].Pair.Name())
	}
}

func TestPairLivePhotos_NotAMOV(t *testing.T) {
	// .m4v は Live Photo 対象外 (MOV のみ)
	files := []*MediaFile{
		mkFile("/src/IMG.HEIC"),
		mkFile("/src/IMG.m4v"),
	}
	PairLivePhotos(files)
	if files[1].Pair != nil {
		t.Errorf(".m4v should not be paired as Live Photo")
	}
}
