# Data Model — photree

**Phase**: 1
**日付**: 2026-04-18
**目的**: 内部で受け渡されるデータ構造と、それらのライフサイクル・不変条件を定義する。

---

## 概念モデル (spec から)

spec.md 「主要エンティティ」に挙げた5概念を、Go 型として具体化する。

```
MediaFile ─┬─→ CaptureDate ─→ DestinationSlot ─→ MoveOutcome
           └─→ AAESidecar (ペア参照)
```

---

## 型定義 (Go レベル)

### 1. `MediaFile` — source の1エントリ

```go
// internal/scanner

type MediaFile struct {
    SourcePath   string    // 解決後の絶対パス
    RelativePath string    // source dir 相対 (再帰時のサブディレクトリ込み)
    Ext          string    // 小文字化した拡張子 (".heic" 等、"." 付き)
    Size         int64     // os.Stat から
    ModTime      time.Time // mtime (撮影日フォールバック用、並列非同期でも不変)
    IsAAE        bool      // ".aae" かどうか (高速判定用キャッシュ)
    Pair         *MediaFile // AAE のみ設定。ペア画像への参照 (同じ親ディレクトリ内)
}
```

**不変条件**:
- `SourcePath` は絶対パス。空でない。
- `RelativePath` は非再帰モードでは基本ファイル名、再帰モードではサブパス込み。
- `Ext` は `strings.ToLower(filepath.Ext(name))` の結果。
- `IsAAE == (Ext == ".aae")`。
- `Pair != nil` の場合、`Pair.IsAAE == false` かつ `filepath.Dir(Pair.SourcePath) == filepath.Dir(SourcePath)`。

**ライフサイクル**: scanner が走査で生成 → importer のタスクチャネルに送られる → worker で消費。生成後は read-only。

---

### 2. `CaptureDate` — 解決済みの撮影日時

```go
// internal/capturedate

type Source int

const (
    SourceSubSecDTO Source = iota + 1  // FR-005 #1
    SourceDTO                          // FR-005 #2
    SourceQTCreationDate               // FR-005 #3
    SourceMvhd                         // FR-005 #4
    SourceCreateDate                   // FR-005 #5
    SourceMtime                        // FR-005 #6
)

type CaptureDate struct {
    Time   time.Time  // ローカル TZ で格納 (Local())
    Source Source     // 採用ソース (verbose 出力用)
}
```

**不変条件**:
- `!Time.IsZero()`。
- `Time.Year() >= 1970 && Time.Before(time.Now().Add(24*time.Hour))` (FR-006)。
- `Source` は定義済み定数のいずれか。

**生成**: `capturedate.Resolve(mf *scanner.MediaFile) (CaptureDate, error)` が FR-005 の優先順位で試行。すべて失敗 (= mtime すら使えないほど異常) した場合のみエラー。通常は mtime が最終救済になる。

---

### 3. `DestinationSlot` — target 内の目指す場所

```go
// internal/mover

type DestinationSlot struct {
    TargetRoot string  // 解決後の <target>
    Year       string  // "2025"
    Day        string  // "2025.03.14"
    Filename   string  // 元ファイル名 (拡張子込み、大文字小文字保持)
}

func (s DestinationSlot) DirPath() string {
    return filepath.Join(s.TargetRoot, s.Year, s.Day)
}

func (s DestinationSlot) FullPath() string {
    return filepath.Join(s.DirPath(), s.Filename)
}
```

**不変条件**:
- `Year == strconv.Itoa(date.Time.Year()) && Day == date.Time.Format("2006.01.02")`
- `Filename != "" && !strings.ContainsRune(Filename, '/')` (path injection 防止)

---

### 4. `MoveOutcome` — 1ファイルの処理結果

```go
// internal/importer

type Outcome int

const (
    OutcomeMoved       Outcome = iota + 1  // 通常の成功移動
    OutcomeRenamed                         // -N サフィックスで衝突回避して移動
    OutcomeSkippedDup                      // byte-identical で source 削除
    OutcomeFailed                          // エラー (err != nil)
)

type Result struct {
    File      *scanner.MediaFile
    Capture   CaptureDate          // verbose 出力用
    Slot      mover.DestinationSlot
    Outcome   Outcome
    FinalPath string               // 実際に置かれたパス (rename 含む)
    Err       error                // Outcome == OutcomeFailed のみ
}
```

**集約 (Run summary)**:

```go
type Summary struct {
    Moved        int  // OutcomeMoved + OutcomeRenamed
    SkippedDup   int  // OutcomeSkippedDup
    Failed       int  // OutcomeFailed
    Interrupted  bool // SIGINT でグレースフル終了した場合 true (FR-034)
}
```

**サマリ行 (FR-027)**:
`fmt.Sprintf("%d photos/movies imported (%d skipped as duplicates)", s.Moved, s.SkippedDup)`
→ `Interrupted == true` なら頭に `"[interrupted] "` を付ける。

---

### 5. `CollisionResolver` — 宛先ディレクトリ単位の `-N` 割り当て

```go
// internal/mover

type CollisionResolver struct {
    mu     sync.Mutex
    byDir  map[string]*dirLock  // key = DirPath
}

type dirLock struct {
    mu sync.Mutex
}

// AllocateName は <dir>/<stem><ext> → <dir>/<stem>-N<ext> の解決を排他で行う。
// 既存ファイルと byte-identical なら "", true ("重複スキップ") を返す。
// 異なれば最終ファイル名 (rename 済み) を返す。
func (r *CollisionResolver) AllocateName(
    ctx context.Context,
    dir, stem, ext string,
    incoming io.ReadSeeker,  // hash 計算に使う
    incomingSize int64,
) (finalName string, isDup bool, err error)
```

**不変条件**:
- 同じ `dir` を2ワーカーが同時に叩いても `dirLock.mu` で直列化される (FR-022)。
- 異なる `dir` は並列可能 (`byDir` map 自体は `r.mu` で短時間ガード、`dirLock` はディレクトリ単位)。

---

### 6. `Config` — CLI 引数から構築する実行設定

```go
// internal/cli

type Config struct {
    Source      string   // 解決後絶対パス
    Target      string   // 解決後絶対パス
    DryRun      bool     // -n / --dry-run (FR-023)
    Verbose     bool     // -v / --verbose (FR-024)
    Jobs        int      // -j N (FR-025、既定 runtime.NumCPU())
    Recursive   bool     // -r / --recursive (FR-032)
}
```

**起動時バリデーション** (FR-001):
- `Source`, `Target` それぞれで `filepath.Abs` + `filepath.EvalSymlinks` → 実在するディレクトリか検査。
- `Source == Target` なら拒否。
- `rel, _ := filepath.Rel(Target, Source); !strings.HasPrefix(rel, "..")` なら `Source ⊂ Target` と判定して拒否。
- `Jobs >= 1`。0 以下は 1 にクランプ。

---

### 7. 状態遷移 — Worker 視点の1ファイル処理

```
[scanner.MediaFile を受信]
         ↓
[capturedate.Resolve]      ── 失敗 (極めて稀)   → Outcome: Failed
         ↓ 成功
[DestinationSlot 組み立て]
         ↓
[dry-run?] ──── Yes ───→    予定アクションを print、outcome は実行時と同じ分類を計算のみ
         ↓ No
[DirPath が存在しなければ MkdirAll]
         ↓
[CollisionResolver.AllocateName]
   ├─ 既存と byte-identical    → source 削除 → Outcome: SkippedDup
   ├─ 別名 (-N) を確保         → move → Outcome: Renamed
   └─ 既存なし                 → move → Outcome: Moved
         ↓
[move: os.Rename / fallback copy+fsync+chtimes+unlink]
         ↓
[Result を集約チャネルへ送信]
```

---

### 8. AAE ペアリングの Pre-scan 方式

**方針**: scanner は source 走査で全エントリを一旦 slice に集める → 同じ親ディレクトリ内で `.AAE` とステム一致する画像を探してペアを結合 → importer のタスクチャネルに流す。

**理由**:
- AAE はペア画像の CaptureDate を借りる必要がある (FR-016, FR-017)。並列処理中にペアが見つかる保証をするには、走査フェーズでペア付けを済ませておくのが単純で確実。
- 10k ファイルの MediaFile slice はメモリ的に問題ない (1 エントリ ~200 bytes * 10k = 2 MB)。

**擬似コード**:
```go
all := scanner.Scan(cfg)  // []*MediaFile
byDirStem := map[string]map[string]*MediaFile{}
for _, mf := range all {
    if mf.IsAAE { continue }
    dir := filepath.Dir(mf.SourcePath)
    stem := strings.TrimSuffix(filepath.Base(mf.SourcePath), mf.Ext)
    byDirStem[dir][strings.ToLower(stem)] = mf
}
for _, mf := range all {
    if !mf.IsAAE { continue }
    dir := filepath.Dir(mf.SourcePath)
    stem := strings.TrimSuffix(filepath.Base(mf.SourcePath), mf.Ext)
    if pair := byDirStem[dir][strings.ToLower(stem)]; pair != nil {
        mf.Pair = pair
    }
}
```

---

## 外部依存の型マッピング

| spec 用語 | Go 型 | パッケージ |
|-----------|-------|-----------|
| Media file | `MediaFile` | `internal/scanner` |
| `.AAE` sidecar | `MediaFile` with `IsAAE == true`, `Pair` 設定 | 同上 |
| Capture date | `CaptureDate` | `internal/capturedate` |
| Destination slot | `DestinationSlot` | `internal/mover` |
| Import run | `Summary` | `internal/importer` |

---

## バリデーション規則まとめ

| 規則 | 参照 | 実装場所 |
|------|------|----------|
| 日付 range (1970 〜 now+24h) | FR-006 | `capturedate.Validate` |
| 拡張子マッチは case-insensitive | FR-008 | `scanner` (`strings.ToLower`) |
| hidden 入れ子スキップ | FR-003 | `scanner.walk` |
| symlink 非追跡 | FR-003 | `os.Lstat` + `os.ModeSymlink` 判定 |
| 再帰時の package dir スキップ | FR-033(b) | `scanner.walk` の除外ルール |
| source/target 関係チェック | FR-001 | `scanner.CheckPaths` |
| メタデータ読み上限 | FR-009 | `io.LimitReader` (512KB) |
| 衝突時の `-N` 割り当て | FR-021, FR-022 | `mover.CollisionResolver` |
| mtime 保持 (跨 FS) | FR-035 | `mover.crossFSMove` → `os.Chtimes` |
| SIGINT グレースフル | FR-034 | `importer.Run` (ctx cancel + 2回目 os.Exit) |

---

**次**: [contracts/cli-contract.md](./contracts/cli-contract.md) で CLI の入出力契約を固定する。
