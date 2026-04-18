package mover

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// CollisionResolver は並列実行時に同じ宛先パスが二重に選ばれないよう予約する。
// FR-022: -N サフィックスの割り当てを serialize する。
//
// 実装: インメモリの reserved セットで「どのワーカーが既にそのパスを取得したか」を追跡する。
// ロックは 1 個の mu だけで全操作をカバー (ディレクトリ単位には分けない)。
// byte-identity 比較のファイル I/O もロック内で行うが、衝突自体が稀なので並列性への
// 影響は小さい。
type CollisionResolver struct {
	mu       sync.Mutex
	reserved map[string]struct{}
}

func NewCollisionResolver() *CollisionResolver {
	return &CollisionResolver{reserved: make(map[string]struct{})}
}

// Resolution は AllocateName の結果。
type Resolution struct {
	// IsDuplicate が true なら既存 target と byte-identical (FR-019/020)。
	IsDuplicate bool
	// FinalName は衝突解決後のファイル名 (衝突なしなら slot.Filename と同一)。
	FinalName string
	// FinalPath は FinalName を含む宛先の絶対パス。
	FinalPath string
}

// AllocateName は slot に対する宛先衝突を解決する。
//
//	(1) 宛先が空 & 予約なし:     FinalName は元のまま、予約登録
//	(2) 宛先に byte-identical:   IsDuplicate=true (呼び出し側が source 削除)
//	(3) 宛先に同名別内容 / 予約済: "-2", "-3", ... の最小未使用を確保 (FR-021)
func (r *CollisionResolver) AllocateName(slot DestinationSlot, incomingPath string) (Resolution, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	fullPath := slot.FullPath()

	// 予約済みなら同名別内容扱い (他ワーカーが既にその名前で入れている想定)
	if _, reserved := r.reserved[fullPath]; reserved {
		return r.allocateSuffixedLocked(slot)
	}

	_, statErr := os.Stat(fullPath)
	if os.IsNotExist(statErr) {
		r.reserved[fullPath] = struct{}{}
		return Resolution{FinalName: slot.Filename, FinalPath: fullPath}, nil
	}
	if statErr != nil {
		return Resolution{}, statErr
	}

	// 既存あり: byte-identical チェック (FR-019)
	same, err := AreIdentical(incomingPath, fullPath)
	if err != nil {
		return Resolution{}, fmt.Errorf("compare %s vs %s: %w", incomingPath, fullPath, err)
	}
	if same {
		return Resolution{IsDuplicate: true, FinalName: slot.Filename, FinalPath: fullPath}, nil
	}
	return r.allocateSuffixedLocked(slot)
}

// allocateSuffixedLocked は "-2", "-3", ... の最小未使用を探して予約する。
// r.mu がロック済みであることが前提。
func (r *CollisionResolver) allocateSuffixedLocked(slot DestinationSlot) (Resolution, error) {
	dir := slot.DirPath()
	stem, ext := splitExt(slot.Filename)
	for n := 2; n < 10000; n++ {
		candidate := fmt.Sprintf("%s-%d%s", stem, n, ext)
		candidatePath := filepath.Join(dir, candidate)

		if _, reserved := r.reserved[candidatePath]; reserved {
			continue
		}
		_, err := os.Stat(candidatePath)
		if os.IsNotExist(err) {
			r.reserved[candidatePath] = struct{}{}
			return Resolution{FinalName: candidate, FinalPath: candidatePath}, nil
		} else if err != nil {
			return Resolution{}, err
		}
		// 既存あり (別内容と仮定) → 次の N
	}
	return Resolution{}, fmt.Errorf("too many collisions in %s", dir)
}

// splitExt は "IMG_1234.jpg" → ("IMG_1234", ".jpg") に分解。
func splitExt(name string) (stem, ext string) {
	e := filepath.Ext(name)
	return strings.TrimSuffix(name, e), e
}
