# Implementation Plan: photree — 写真・動画の撮影日振り分け CLI

**Branch**: `001-photo-date-sorter` | **Date**: 2026-04-18 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/001-photo-date-sorter/spec.md`

## Summary

`photree` は `<source_dir>` の写真・動画を撮影日 (EXIF / QuickTime メタデータ、mtime フォールバック) で `<target_dir>/YYYY/YYYY.MM.DD/` 階層へ振り分ける単一バイナリ CLI。既存 Bash スクリプト `/Users/alpaca/bin/importphoto` を Go で再実装する。主な狙いは **(a) `exiftool` 依存排除**、**(b) File Modification Date 誤判定の解消**、**(c) 桁違いの高速化 (目標 ≥1000 files/sec)**。

**技術アプローチ**:
- Go 標準ライブラリのみで EXIF / ISO BMFF (HEIC, MP4/MOV) / PNG `eXIf` をヘッダ数百 KB 読みで自前パース。
- `errgroup` + セマフォで I/O + CPU のパイプライン並列化。`runtime.NumCPU()` 既定。
- 移動は同一 FS なら `os.Rename` (atomic)、跨 FS なら stream copy + `fsync` + `os.Chtimes` (mtime 保持) + 元削除。
- 衝突は SHA-256 ベースの byte-identity 検査 → 一致なら source 削除、差異があれば `-N` サフィックス付きリネーム。
- SIGINT は `signal.Notify` → `context.Cancel` で in-flight 完了後サマリ出力・exit 130。

## Technical Context

**Language/Version**: Go 1.22+ (開発環境の Homebrew 版は 1.26.2。stdlib-only 縛り)
**Primary Dependencies**: なし (標準ライブラリのみ。`encoding/binary`, `io`, `os`, `path/filepath`, `crypto/sha256`, `sync`, `context`, `os/signal`, `flag`, `runtime`, `golang.org/x/sync/errgroup` は stdlib ではなく `x/sync` なので **不使用** とし、自作ワーカープールで代替)
**Storage**: ファイルシステムのみ (DB 不使用。source/target はローカル FS を想定)
**Testing**: `go test ./...` (標準 testing パッケージ)。各パーサ配下に `testdata/` を置き、微細な合成サンプル (100KB 以下) で検証
**Target Platform**: macOS (Apple Silicon / Intel)、Linux (amd64 / arm64)。CLI 単一バイナリ
**Project Type**: Single-binary CLI tool
**Performance Goals**: ≥1000 files/sec on local SSD (SC-001)、メタデータ抽出は先頭最大 512KB 読みで完結
**Constraints**: ランタイム依存ゼロ (外部バイナリ不使用)、常駐メモリ ≤200MB @ 10k files (SC-007)、跨 FS コピー時も mtime 保持 (FR-035)
**Scale/Scope**: 単一ユーザ、単一プロセス。最大実行規模: 10,000 files / ~50GB (典型的な iPhone 年次アーカイブ)

未解決の `NEEDS CLARIFICATION` なし。`/speckit-clarify` で 6 項目を解決済み (spec.md の Clarifications セクション参照)。

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

`.specify/memory/constitution.md` は未カスタマイズ (テンプレート placeholders のまま) のため、正式な原則ゲートは存在しない。代わりに以下の非公式プロジェクト原則を自主ゲートとする:

| 原則 | 適合 | 根拠 |
|------|------|------|
| ランタイム依存ゼロ | ✅ | stdlib-only、`exiftool` 非呼出 (FR-010) |
| 単一責務の内部パッケージ構成 | ✅ | 各フォーマットパーサ (jpeg/heif/quicktime/png) を独立パッケージに分離、`capturedate` で合成 |
| テスト可能性 | ✅ | フォーマットパーサ・priority chain・collision 処理は純粋関数で実装 → unit test 容易 |
| CLI 契約の明示 | ✅ | `contracts/cli-contract.md` で flag / exit code / 出力フォーマットを確定させる |
| YAGNI | ✅ | RAW パーサ・GPS・再帰的 `.AAE` ペアリング・quiet/copy フラグ等は v1 スコープ外と Assumptions に明記 |

**Gate (Pre-Phase 0)**: PASS。Complexity Tracking セクションに記載する逸脱なし。

**Re-evaluation (Post-Phase 1)**: PASS。research.md / data-model.md / contracts/cli-contract.md を通じて、ランタイム依存ゼロ・単一責務パッケージ分離・テスト可能性・CLI 契約明示・YAGNI の 5 原則はいずれも具体設計で維持されている (stdlib のみで EXIF/BMFF/QuickTime/PNG を自前処理、循環依存なし、パーサは純粋関数、CLI 入出力は `contracts/cli-contract.md` で固定、RAW/GPS/quiet/copy は明示的スコープ外)。設計による新たな原則違反なし。

## Project Structure

### Documentation (this feature)

```text
specs/001-photo-date-sorter/
├── spec.md                 # /speckit-specify 出力 (済)
├── plan.md                 # このファイル (/speckit-plan 出力)
├── research.md             # Phase 0 出力
├── data-model.md           # Phase 1 出力
├── quickstart.md           # Phase 1 出力
├── contracts/
│   └── cli-contract.md     # Phase 1 出力 (CLI インターフェース契約)
├── checklists/
│   └── requirements.md     # /speckit-specify 出力 (済)
└── tasks.md                # /speckit-tasks で後日生成 (本コマンドでは作らない)
```

### Source Code (repository root)

```text
photree/
├── cmd/
│   └── photree/
│       └── main.go                # エントリポイント (flag 解析、signal handling、pipeline 起動)
├── internal/
│   ├── exif/
│   │   ├── tiff.go                # TIFF header / IFD walker
│   │   ├── tags.go                # 0x9003 DateTimeOriginal, 0x9004 CreateDate,
│   │   │                          #   0x9291 SubSecTimeOriginal, 0x9011 OffsetTimeOriginal
│   │   └── *_test.go
│   ├── jpeg/
│   │   ├── scan.go                # SOI→APP1 (FFE1) マーカースキャン、"Exif\0\0" 検査
│   │   └── *_test.go
│   ├── heif/
│   │   ├── bmff.go                # ISO BMFF ボックスパーサ (ftyp/meta/iinf/iloc/idat)
│   │   ├── exif_item.go           # meta 内 Exif item を抽出
│   │   └── *_test.go
│   ├── quicktime/
│   │   ├── box.go                 # moov/mvhd/meta/ilst ボックスナビゲータ
│   │   ├── mvhd.go                # creation_time (1904-01-01 UTC 起点) パーサ
│   │   ├── ilst.go                # com.apple.quicktime.creationdate 抽出
│   │   └── *_test.go
│   ├── pngexif/
│   │   ├── chunk.go               # PNG chunk iterator → eXIf 抽出
│   │   └── *_test.go
│   ├── capturedate/
│   │   ├── resolve.go             # FR-005 の優先順位チェーン
│   │   ├── validate.go            # FR-006 の valid 判定 (1970 〜 now+24h)
│   │   └── *_test.go
│   ├── scanner/
│   │   ├── scan.go                # source 走査 (非再帰/再帰、FR-003/033 除外)
│   │   ├── aae.go                 # 同一親ディレクトリ内 AAE ペアリング
│   │   ├── pathcheck.go           # source/target 関係検査 (FR-001)
│   │   └── *_test.go
│   ├── mover/
│   │   ├── move.go                # os.Rename → fallback copy+fsync+chtimes+delete
│   │   ├── hash.go                # SHA-256 ストリーミング (size 比較で短絡)
│   │   ├── collision.go           # per-dir mutex + `-N` suffix allocator
│   │   └── *_test.go
│   ├── importer/
│   │   ├── pipeline.go            # ワーカープール + コンテキスト伝播 + 進捗集約
│   │   ├── worker.go              # 1 ファイルあたりの capture→move 処理
│   │   └── *_test.go
│   └── cli/
│       ├── flags.go               # flag パーサ (-n/-v/-j/-r/-h)
│       ├── output.go              # 行アトミック stdout writer (sync.Mutex)
│       └── *_test.go
├── testdata/                      # e2e 用の合成サンプル集
│   ├── iphone_heic_sample.heic    # (数 KB 合成サンプル)
│   ├── jpeg_with_exif.jpg
│   ├── mov_with_mvhd.mov
│   └── ...
├── go.mod
└── README.md
```

**Structure Decision**: Single-project Go CLI レイアウト (Technical Context の "Project Type: Single-binary CLI tool" に対応)。公開 API を持たないので `pkg/` は不要、すべて `internal/` 配下。各メディアフォーマットパーサを独立パッケージに切り出すのは (a) テスト容易性、(b) 将来 RAW を足すときの拡張点を明確化するため。

## Complexity Tracking

> Constitution Check 通過、逸脱なし。

該当なし。

---

**Phase 0/1 artifacts**: [research.md](./research.md), [data-model.md](./data-model.md), [contracts/cli-contract.md](./contracts/cli-contract.md), [quickstart.md](./quickstart.md)
