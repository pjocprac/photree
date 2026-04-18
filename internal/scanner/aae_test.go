package scanner

import (
	"path/filepath"
	"testing"
)

func TestPairAAE_BasicPair(t *testing.T) {
	files := []*MediaFile{
		mkFile("/src/IMG_1234.HEIC"),
		mkFile("/src/IMG_1234.AAE"),
	}
	PairAAE(files)
	aae := files[1]
	if aae.Pair == nil {
		t.Fatal("expected Pair to be set")
	}
	if aae.Pair.Name() != "IMG_1234.HEIC" {
		t.Errorf("pair name: got %q", aae.Pair.Name())
	}
}

func TestPairAAE_OrphanAAE(t *testing.T) {
	files := []*MediaFile{
		mkFile("/src/IMG_1234.AAE"),
		mkFile("/src/other.jpg"),
	}
	PairAAE(files)
	if files[0].Pair != nil {
		t.Errorf("orphan AAE should have Pair==nil, got %q", files[0].Pair.Name())
	}
}

func TestPairAAE_CaseInsensitiveStem(t *testing.T) {
	files := []*MediaFile{
		mkFile("/src/IMG_1234.HEIC"),
		mkFile("/src/img_1234.aae"), // stem case differs
	}
	PairAAE(files)
	if files[1].Pair == nil || files[1].Pair.Name() != "IMG_1234.HEIC" {
		t.Errorf("case-insensitive stem match failed: %v", files[1].Pair)
	}
}

func TestPairAAE_OnlyWithinSameDirectory(t *testing.T) {
	// 再帰モード (FR-016 後半): 別サブディレクトリの同名画像とはペアリングしない。
	files := []*MediaFile{
		mkFile("/src/sub1/IMG_1234.HEIC"),
		mkFile("/src/sub2/IMG_1234.AAE"),
	}
	PairAAE(files)
	if files[1].Pair != nil {
		t.Errorf("AAE in /src/sub2 should not pair with image in /src/sub1, got %q", files[1].Pair.SourcePath)
	}
}

func TestPairAAE_MultipleImageCandidates(t *testing.T) {
	// 同じステムで拡張子違いの画像が複数 → 最初に見つかったものを採用。
	files := []*MediaFile{
		mkFile("/src/IMG_1234.jpg"),
		mkFile("/src/IMG_1234.HEIC"),
		mkFile("/src/IMG_1234.AAE"),
	}
	PairAAE(files)
	if files[2].Pair == nil {
		t.Fatal("expected pair")
	}
	// .jpg が先に index に入っているので .jpg が採用される
	if files[2].Pair.Name() != "IMG_1234.jpg" {
		t.Errorf("expected first-found image; got %q", files[2].Pair.Name())
	}
}

func mkFile(path string) *MediaFile {
	name := filepath.Base(path)
	ext, isAAE := classify(name)
	return &MediaFile{
		SourcePath:   path,
		RelativePath: name,
		Ext:          ext,
		IsAAE:        isAAE,
	}
}
