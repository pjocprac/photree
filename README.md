# photree

写真・動画を撮影日で `YYYY/YYYY.MM.DD/` 階層に振り分ける CLI ツール。既存の Bash スクリプト `importphoto` を Go で再実装し、`exiftool` 非依存・mtime 誤判定なし・高速化 (目標 ≥1000 files/sec) を達成する。

## 使い方

```
photree [options] <source_dir> <target_dir>
```

| フラグ | 説明 |
|--------|------|
| `-n`, `--dry-run` | 何が起きるかだけ表示、ファイルは動かさない |
| `-v`, `--verbose` | 各ファイルの採用された日付ソースを表示 |
| `-j N`, `--jobs N` | 並列処理数 (既定: 論理 CPU 数) |
| `-r`, `--recursive` | サブディレクトリも再帰的に走査 |
| `-h`, `--help` | ヘルプ表示 |

詳細は [contracts/cli-contract.md](./specs/001-photo-date-sorter/contracts/cli-contract.md) 参照。

## ビルド

```
make build         # bin/photree
make test          # 全テスト
make install       # $GOBIN (既定 ~/bin) へインストール
```

Go 1.22+ が必要。依存はすべて標準ライブラリのみ (ランタイム依存ゼロ)。

## ステータス

開発中 (spec-kit ワークフロー)。仕様は [specs/001-photo-date-sorter/](./specs/001-photo-date-sorter/) を参照。
