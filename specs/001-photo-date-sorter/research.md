# Research — photree 実装技術調査

**Phase**: 0
**日付**: 2026-04-18
**目的**: spec.md の機能要件を Go 標準ライブラリのみで満たす実装技術を確定する。NEEDS CLARIFICATION 項目は存在しない (clarify 済) ため、本書は「各実装ポイントの技術選定と根拠」のまとめである。

---

## 1. EXIF (TIFF IFD) パース

**Decision**: 自前で TIFF ヘッダ (`II*\0` little-endian / `MM\0*` big-endian) → IFD0 → Exif SubIFD (Tag `0x8769`) の範囲を `encoding/binary` でパースする。必要なタグは 4 種のみ: `0x9003 DateTimeOriginal`、`0x9004 CreateDate`、`0x9291 SubSecTimeOriginal`、`0x9011 OffsetTimeOriginal`。

**Rationale**:
- Go 標準ライブラリには EXIF パーサがない。サードパーティ (`rwcarlsen/goexif`) 不使用 (stdlib-only 縛り、FR-010 の精神に合致)。
- TIFF/EXIF フォーマットは well-documented (ExifTool のソースが事実上の参照)。必要タグが4種だけなら自前パーサは 200 行未満で書ける。
- エンディアン・オフセット再入 (IFD 内の value が長い場合の間接参照) だけ正確に扱えば、未知タグは単純に skip できる。

**Alternatives considered**:
- `rwcarlsen/goexif`: 機能過多で依存が増える。stdlib-only 原則に反する。
- `exiftool` の `-stay_open` モード呼出: FR-010 で禁止。

**実装ノート**:
- オーバーリード対策: IFD の entry count が異常値 (例: 10000 超) のときは malformed として打ち切る。
- ASCII 値 (日時は `YYYY:MM:DD HH:MM:SS\0` 20 bytes) は末尾 NUL を除去。

---

## 2. JPEG APP1 (FFE1) セグメントの探索

**Decision**: ファイル先頭から SOI (`FFD8`) を検証した後、セグメントごとに `FF<marker> <length big-endian 2 bytes>` を順次スキャンし、`FFE1` で始まり "Exif\0\0" 識別子を持つセグメントを見つけたらその後の TIFF データに進む。SOS (`FFDA`) に到達した時点で打ち切り (画像データ開始)。

**Rationale**:
- JPEG はメタデータが画像データより手前にある規約。SOS 前までで高々数十 KB。FR-009 (先頭数百 KB 上限) を容易に満たす。
- APP1 は先頭寄りに固まるので `bufio.Reader` の 64KB バッファで大抵足りる。一応 512KB までは許容する (オーバーサイズなプレビュー XMP が APP1 に乗るケース対応)。

**Alternatives considered**:
- `image/jpeg` パッケージ: デコーダなのでメタデータには触れない。不採用。

**実装ノート**:
- APP1 のサイズ上限は 65,533 bytes (16bit length から 2 を引いた値)。単一 APP1 に収まらない XMP などは複数セグメントに分散するが、EXIF は必ず先頭 APP1 に来るので初回だけ見れば良い。

---

## 3. HEIC / HEIF (ISO BMFF) の Exif item 抽出

**Decision**: ISO BMFF (ISO/IEC 14496-12) の box (ヘッダ 8 bytes: `size[4]` + `type[4]`) を再帰的に走査。`meta` box 内の `iinf` (item info) から `Exif` item ID を特定し、`iloc` (item location) が指すオフセット/サイズから TIFF バイト列を取り出す。TIFF バイトの先頭には4バイトの `exif_header_offset` が付くので、それを skip してから EXIF パーサに渡す。

**Rationale**:
- HEIC は ISO BMFF コンテナに HEVC 画像 + EXIF item を格納。ボックス構造は MP4 と共通で、追加で必要なのは `meta` / `iinf` / `iloc` の3つだけ。
- `idat` (item data) ではなく `iloc` 参照のほうがファイル先頭寄りにあることが多く、先頭 512KB 読みでヒット率が高い。
- 標準仕様 (ISO/IEC 23008-12) は公開されている。`libheif` など外部依存は不要。

**Alternatives considered**:
- CGo で `libheif` バインディング: ランタイム依存排除要件に抵触。

**実装ノート**:
- 64bit サイズ box (`size == 1`、後続 8bytes に actual size) にも対応。
- `meta` は FullBox (version + flags の 4 bytes を追加で読む)。`iinf` は version によってレイアウトが変わるので version 0/1 両対応。

---

## 4. MP4 / MOV (QuickTime) creation_time の抽出

**Decision**: box 走査で `moov/mvhd` と `moov/meta/ilst/©day` を両方探す。優先順位 (FR-005) に従い ilst の `com.apple.quicktime.creationdate` (FourCC `©day`) を先に試し、無ければ `mvhd` の `creation_time` を使う。

**Rationale**:
- iPhone 動画は `moov/meta/ilst/©day` に ISO-8601 + TZ 付き文字列を持つので優先。
- `mvhd` は 1904-01-01 00:00:00 UTC 起点の秒数 (version 0: 32bit / version 1: 64bit)。`seconds - 2082844800` で Unix epoch へ変換 → `time.Unix(...).Local()` でローカル時刻へ。
- `moov` atom が末尾配置 (streamable 化されていない動画) の場合、先頭 512KB では見つからない。この場合は `stco` / `mdat` のサイズを先頭から推測できないので、**ファイル末尾からも追加で 512KB 読む**フォールバックを入れる。

**Alternatives considered**:
- 素朴に先頭 N バイトだけ見る: AirDrop 経由の MOV はしばしば末尾 moov になっており取りこぼす。許容できない。
- ファイル全体を読む: FR-009 に反する。

**実装ノート**:
- 先頭 512KB で `moov` box が見つからなければ、`os.Seek(-512*1024, SeekEnd)` でさらに末尾を読む。これで 1MB 読みに収まる。
- `ftyp` (先頭) → `mdat` (大) → `moov` (末尾) のケースは一般的。

---

## 5. PNG `eXIf` チャンク

**Decision**: PNG signature (`89 50 4E 47 0D 0A 1A 0A`) を検証後、`<length(4)> <type(4)> <data(length)> <crc(4)>` のチャンクを順次走査し、type が `eXIf` のものを見つけたらデータを EXIF パーサに渡す。無ければ mtime フォールバック (FR-005 の最終段)。

**Rationale**:
- PNG の `eXIf` チャンクは 2017 年に標準化 (PNG 1.3 extension)。撮影アプリ側でサポートが始まっているが、一般的なスクリーンショット PNG には付かない。
- チャンク iterator は 30 行で書ける。CRC 検証は省略 (壊れている PNG はそもそもフォールバックで十分)。

**Alternatives considered**:
- `image/png` 使用: デコード不要なのでオーバーヘッド。チャンク iterator を自作した方が軽い。

---

## 6. Atomic rename / 跨 FS copy+fsync+chtimes

**Decision**:
- 同一 FS: `os.Rename(src, dst)` 1 発。失敗時 (通常は EXDEV = cross-device link not permitted) に fallback へ。
- 跨 FS: (a) `os.OpenFile(dst, O_WRONLY|O_CREATE|O_EXCL, 0644)` で新規作成、(b) `io.Copy` で stream copy、(c) `f.Sync()` で fsync、(d) `f.Close()`、(e) `os.Chtimes(dst, atime, src_mtime)` で mtime 復元、(f) `os.Remove(src)`。(a)〜(e) の途中で失敗したら `os.Remove(dst)` で掃除。

**Rationale**:
- `os.Rename` は POSIX 上では inode 移動のみで atomic。mtime / permissions は自動保持。
- 跨 FS の場合、`syscall.Rename` が EXDEV を返す。別関数にフォールバックするのが idiomatic。
- fsync なしでは power loss 時に target が truncated / 無内容で残るリスク。SC-003 の冪等性を守るため必須。
- `os.Chtimes` で `src_mtime` を明示的に復元することで FR-035 を満たす。

**Alternatives considered**:
- `sendfile(2)` (Linux): より高速だが stdlib から直接呼べない。`io.Copy` は十分高速 (`copy_file_range` を Linux では自動使用する Go 1.22+ の最適化がある)。
- 部分書き込みチェックサム: 過剰。fsync で十分。

**実装ノート**:
- Windows 未サポートを明示 (permissions/fsync 周りの差異)。macOS + Linux のみ。

---

## 7. SHA-256 ベースの byte-identity 検査

**Decision**:
1. 既存ファイルと incoming のサイズをまず比較。サイズが違えば即「非一致」と判定 (FR-021 → suffix rename へ)。
2. サイズが同じなら両方の内容を並行ストリームして SHA-256 を計算、同一なら「重複」(FR-020 → source 削除)。

**Rationale**:
- 大多数の衝突候補はサイズ時点で弾ける。無駄な full-read を避ける。
- SHA-256 のストリーム計算は Go stdlib `crypto/sha256` + `io.Copy` で 1 パス。典型的な iPhone HEIC (2MB) で 5ms 以下。
- spec が「SHA-256 もしくは equivalent byte-identical check」と書いているので、サイズ短絡 + SHA-256 で equivalent を満たす。

**Alternatives considered**:
- 素朴 bytewise 比較 (`bytes.Equal` for streaming): サイズ同一以降はどちらも full read。SHA-256 は衝突確率が天文学的に小さく、実装がシンプル。
- 先頭 N KB だけ比較: 末尾が違う同サイズファイルを誤って重複判定するリスク。不採用。

---

## 8. SIGINT グレースフルシャットダウン

**Decision**: `signal.Notify` で `SIGINT` を `os/signal` のチャネルに流す。1 回目の受信で `context.CancelFunc` を呼ぶ → ワーカーは "次の1ファイルを取り掛かる前に" コンテキストをチェックして早期 return。既に移動中のファイルは完結させる (FR-034)。2 回目の SIGINT を受け取ったら `os.Exit(130)` で即時終了。

**Rationale**:
- Go idiomatic: context と signal の組み合わせ。
- 1ファイルの move は atomic/crash-safe なので、完結させても半途中状態にはならない。
- 2 回目の即時終了はユーザーが「もう待てない」シグナル。Go ランタイムが mutex を握ったまま exit しても問題ないのは、外に露出している共有状態がないから。

**Alternatives considered**:
- 1 回目でも即時 exit: in-flight の fsync や chtimes が打ち切られるリスク。不採用。
- 3 回目まで粘る: 過剰。

**実装ノート**:
- メインゴルーチンで signal を監視し、2 回目のカウントを手動保持。
- ワーカーの `ctx.Done()` チェックは (a) 次のタスク取得時、(b) 長時間 I/O の間では acceptable なしきい値。

---

## 9. 並列化パターン

**Decision**: スタンダードライブラリのみで自作の固定サイズワーカープール。
- `make(chan Task, jobs*2)` でタスクチャネル、`jobs` 個のゴルーチンが `for task := range ch { ... }` で消費。
- 完了は `sync.WaitGroup` で同期。
- エラーは errors channel に集約し、メインで `len > 0` なら non-zero 終了 (FR-029)。

**Rationale**:
- `golang.org/x/sync/errgroup` は便利だが stdlib 外。40 行程度の自作で同等の挙動が得られる。
- `-j N` (FR-025) でワーカー数を直接コントロールできる。

**Alternatives considered**:
- `errgroup.Group` + `SetLimit`: 依存を 1 つ増やすだけなので許容範囲という見方もあるが、ポリシー優先。
- ゴルーチン都度生成 (`go func()` で unbounded): 10k ファイルで 10k ゴルーチン、メモリと context switch 過多。

---

## 10. 行アトミック stdout 書き込み

**Decision**: `cli.Output` 構造体に `sync.Mutex` を持たせ、`Printf`/`Println` で mutex を取ってから `fmt.Fprintln(os.Stdout, ...)` する。1 行 = 1 Lock/Unlock。サマリもここから出す。

**Rationale**:
- Go の `os.Stdout.Write` は 1 syscall が atomic だが、`fmt.Fprintf` は内部で複数回 `Write` を呼ぶ可能性がある。mutex で 1 行単位に押さえるのが確実 (FR-027)。
- `bufio.Writer` でバッファリングしたくなるが、途中クラッシュや SIGINT 時にバッファが flush されない未確定出力が残るリスクがあるので直書きにする。

**Alternatives considered**:
- stderr と stdout を別ルートにする: FR-029 で error は stderr、それ以外は stdout と既に仕様化。同じ mutex で統一する必要はなく、エラー出力は `fmt.Fprintln(os.Stderr, ...)` を別 mutex で保護。

---

## 11. タイムゾーン処理

**Decision**:
- EXIF `OffsetTimeOriginal` (`+09:00` 等) があれば `time.Parse("2006:01:02 15:04:05-07:00", combined)` で UTC 基準点を得て `.Local()` で変換。
- `mvhd` は UTC 固定なので `time.Unix(epoch, 0).Local()`。
- `com.apple.quicktime.creationdate` は RFC3339 ライク (`2025-04-01T12:34:56+09:00`) を想定。`time.Parse(time.RFC3339, ...)` で直接パース。
- いずれも最終的にローカル TZ で `YYYY`/`MM`/`DD` を取り出してフォルダ名を組む (FR-011、Assumptions の TZ 条項)。

**Rationale**:
- Go の `time` パッケージは zone-aware。IANA TZ データベースを埋め込んだローカル TZ で `Format("2006/2006.01.02")` 等の整形が簡潔。
- `LoadLocation` は使わない (OS の `TZ` env var / `/etc/localtime` に従う)。

---

## 12. パッケージ依存グラフ

```text
cmd/photree → internal/cli
             → internal/importer
                ↓
              internal/scanner (走査 + AAE ペアリング + 経路検査)
              internal/mover   (rename/copy/collision/hash)
              internal/capturedate (priority chain)
                ↓
              internal/jpeg ─→ internal/exif
              internal/heif ─→ internal/exif
              internal/pngexif ─→ internal/exif
              internal/quicktime
```

循環依存なし。各パーサ層は `exif` を共有 (HEIC/JPEG/PNG が TIFF ブロックを取り出す点が共通)。`quicktime` は独自のタグ表現なので `exif` に依存しない。

---

## 13. テスト戦略

**Decision**:
- 各パーサの unit test: `testdata/` に合成した最小バイナリ (数 KB) を置く。合成はテストコード内で構築する (バイト列手書き) のが基本。実写真を置くとサイズが膨らむため。
- `capturedate` の priority chain test: モックした抽出結果で優先順位を検証。
- `mover` の collision test: `t.TempDir()` でサンドボックスを作り、同名/異名 + 同内容/異内容の4象限を網羅。
- `scanner` の recursive + AAE pairing test: `t.TempDir()` に木構造を作って走査。`.photoslibrary` ダミーを作ってスキップされることも確認。
- e2e test: `cmd/photree/` から `testMain` で実ビルドを呼び、--dry-run と実走の両方を検証 (SC-006)。
- パフォーマンステスト: ベンチマーク (`go test -bench`) で 1000 files を `t.TempDir()` に生成し 1 秒以内に走るか測る (SC-001 の CI 可観測性)。

**Rationale**:
- 合成バイナリなら生成は決定論的で CI 環境を問わない。
- 実写真サンプルは EXIF の "地域性 (TZ 等)" で再現性が揺れることがある。

---

## 結論

すべての実装ポイントが stdlib-only で実現可能。外部依存ゼロの制約に抵触する箇所なし。次フェーズ (Phase 1) で data-model / CLI contract / quickstart を確定させ、`/speckit-tasks` で具体タスクに落とす。
