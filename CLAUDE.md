# photree 開発ガイド (Claude Code 向け)

`photree` は写真・動画を撮影日で振り分ける Go 製 CLI。仕様は [specs/001-photo-date-sorter/](./specs/001-photo-date-sorter/)。

## 技術スタック

- **Go 1.22+** (開発環境は Homebrew 版 1.26、最低要件は go.mod の `go 1.22`)
- **標準ライブラリのみ** — 外部モジュール不使用。`golang.org/x/sync/errgroup` も使わず、固定サイズワーカープールを自作 (`internal/importer/worker_pool.go`)
- `encoding/binary`, `crypto/sha256`, `context`, `sync`, `os/signal`, `flag`, `filepath.WalkDir`, `io/fs` 等を使用

## プロジェクト構成

```text
cmd/photree/              # エントリポイント (main.go) と e2e テスト
internal/
  cli/                    # flag 解析 (-n/-v/-j/-r/-h)、path 検証、行アトミック出力
  scanner/                # source 走査: ScanFlat / ScanRecursive / PairAAE / exclude (macOS パッケージ)
  exif/                   # TIFF ヘッダ + IFD iterator、DateTimeOriginal 等の抽出
  jpeg/                   # JPEG APP1 (FFE1) → Exif\0\0 → TIFF
  heif/                   # ISO BMFF box parser → meta/iinf/iloc → Exif item
  quicktime/              # moov/mvhd (1904 epoch)、moov/meta/ilst/©day
  pngexif/                # PNG eXIf チャンク
  capturedate/            # FR-005 の 6 段優先順位チェーン + valid 判定 (FR-006)
  mover/                  # os.Rename / 跨 FS copy+fsync+chtimes+remove、SHA-256 byte-identity、衝突 -N リネーム
  importer/               # worker pool、SIGINT handler、Summary、pipeline、result
testdata/                 # 合成メディアサンプル (必要時)
```

## よく使うコマンド

```
make build        # bin/photree へビルド
make test         # 全パッケージ go test
make bench        # パフォーマンスベンチ (>= 1000 files/sec)
make vet          # go vet
make fmt          # gofmt -w
make install      # $GOBIN へコピー
```

個別テスト:
- `go test ./internal/capturedate/...` — 優先順位チェーン
- `go test -run TestMemoryUnder200MB ./internal/importer/` — SC-007 検証
- `go test -bench=BenchmarkRun1000Files -benchtime=1x ./internal/importer/` — SC-001 計測

## コーディング方針

- **stdlib のみ** を厳守。`x/sync`, `x/tools` 等も不可。
- **コメントは非自明な WHY に限る**。`// Open file` のような what 系は書かない。仕様上の制約 (FR-xxx) や rationale は残す。
- **テストは実装と同じディレクトリ** に `*_test.go` で置く。合成バイナリを手で組み立てるヘルパー関数は各テストファイル内に閉じる (共有ヘルパーは避ける)。
- **インポート順**: stdlib → 空行 → 自リポジトリ。自動で gofmt が整える。
- **エラーラップ**: `fmt.Errorf("context: %w", err)` で `errors.Is/As` 互換を保つ。
- **goroutine と context**: ワーカーは `select { <-ctx.Done(); <-ch }` 形式で cancel に即応する。`for range ch` のみにするとブロックして抜けられない。

## 仕様・設計ドキュメントとの対応

コード上に `FR-xxx` や `SC-xxx` を引用したコメントは、[specs/001-photo-date-sorter/spec.md](./specs/001-photo-date-sorter/spec.md) の機能要件 / 成功基準を参照している。変更の際は spec も更新するか、clarify フェーズに戻して整合を取る。

## 重要な挙動 (Clarifications)

- **SIGINT**: 1 回目で in-flight を完結させ exit 130、2 回目で即時強制終了
- **mtime 保持**: 跨 FS copy でも `os.Chtimes` で復元 (FR-035)
- **AAE ペア**: 同じ親ディレクトリ内限定 (再帰時も)
- **Live Photo ペア** (FR-042): `.MOV` が同ステムの画像 (HEIC/HEIF/JPG/JPEG/PNG) にペア付け。borrow は `mf.Pair != nil` で判定 (AAE と Live Photo 両方をカバー)、種別判定はもう使わない
- **source/target 交差**: `source == target` と `source ⊂ target` は起動時エラー (`target ⊂ source` は FR-033d で走査除外)
- **並列出力**: 行アトミックのみ保証、順序は非決定的
- **実行前確認** (FR-036/037): 非 dry-run 時は `source → target` を提示して `[Y/n]` 確認。target 未存在ならキャレット行で作成範囲を明示し確認後に `MkdirAll`。`-y`/`--yes` で確認スキップ、非 TTY で `-y` 無しは exit 2
- **TTY 判定は `cli.IsTerminalFunc` 経由**: デフォルトは stdin が `*os.File` の CharDevice かを見る。テストでは hook を差し替えて TTY/非 TTY を強制できる (`cmd/photree/e2e_confirm_test.go` の `forceTTY`)
- **`main.Version` は `ldflags` で注入** (FR-038): `Makefile` の `VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)` を `-ldflags "-X main.Version=..."` で埋め込む。テスト時は `dev` のまま
- **`--copy` と `--group-by`** は `RunConfig.Copy` / `RunConfig.Granularity` 経由で worker に伝搬。`mover.BuildSlot` は `Granularity` を取って Year-only / YYYY-MM / YYYY-MM-DD を切り替える (FR-011/041)

<!-- MANUAL ADDITIONS START -->
<!-- MANUAL ADDITIONS END -->
