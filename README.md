# photree

写真・動画を撮影日で `YYYY/YYYY-MM-DD/` 階層に振り分ける CLI ツール。`exiftool` 非依存、mtime に頼らず EXIF / QuickTime メタデータから撮影日時を直接抽出、並列処理で高速 (~8000 files/sec on Apple M1 Max)。Go 標準ライブラリのみ、単一バイナリで配布可能。

## 特徴

- **ランタイム依存ゼロ** — `go build` で単一バイナリ、`exiftool` 等の外部ツール不要
- **撮影日時を正しく拾う** — EXIF (JPEG/HEIC/AVIF/PNG/WebP/RAW) と QuickTime (MP4/MOV) を自前パースし、クラウド同期で mtime がリセットされていても本来の撮影日に振り分ける。RAW は CR2/NEF/ARW/DNG/ORF/RW2/RAF/CR3 に対応
- **高速** — 並列ワーカー + ヘッダ数百 KB のみ読む設計で、ローカル SSD 上 1000 files を 150 ms 未満で処理
- **安全** — atomic rename / 跨 FS では copy + fsync + chtimes + delete、衝突時は `-N` サフィックスで保存 (上書きしない)、重複は SHA-256 で検出して source を掃除
- **iPhone フレンドリー** — `.AAE` 編集情報、および Live Photo の `.MOV` (同ステムの HEIC/JPG と自動ペアリング) はペア画像と同じ日付フォルダへ追従

## インストール

```
git clone https://github.com/pjocprac/photree
cd photree
make install      # $GOBIN (既定 ~/bin) へ配置
```

または直接ビルド:

```
make build        # bin/photree
```

Go 1.22+ が必要。依存は全て標準ライブラリのみ。

## 使い方

```
photree [options] <source_dir> <target_dir>
```

| フラグ | 説明 |
|--------|------|
| `-n`, `--dry-run` | 実際の変更を行わず、予定アクションだけを表示 |
| `-v`, `--verbose` | 各ファイルに採用された日付ソース (EXIF タグ名、mvhd、mtime 等) を追記 |
| `-j N`, `--jobs N` | 並列処理数 (既定: 論理 CPU 数) |
| `-r`, `--recursive` | サブディレクトリも再帰的に走査。dot-dir / macOS パッケージ / symlink / target サブツリーは自動除外 |
| `-y`, `--yes` | 実行前の `[Y/n]` 確認をスキップ (CI/スクリプト用) |
| `-q`, `--quiet` | per-file 行を抑止 (ヘッダ・サマリは残す) |
| `--copy` | move ではなく複製。source も残る。重複検出時も source は削除しない |
| `--group-by G` | 宛先の粒度: `day` (既定) / `month` / `year` |
| `--progress` | 取り込み中の進捗行 (`N/M files (P%)`) を stderr に描画 (TTY 必須、非 TTY では無視) |
| `-V`, `--version` | バージョン情報を表示して終了 |
| `-h`, `--help` | ヘルプ表示 |

### 実行前確認

デフォルトでは実行前に `source` と `target` のパスを表示し `[Y/n]` の確認を求めます (Enter で続行)。`target` が未存在の場合は「どこから新規作成されるか」をキャレット (`^^^`) で明示した上で確認します:

```
Run import:
  from: /Users/you/Downloads/AirDrop
  to:   /Users/you/Archive/2025/new-import
                           ^^^^^^^^^^^^^^^ to create
Proceed and create missing directories? [Y/n] 
```

`--yes` / `-y` で確認をスキップ。非 TTY (pipe/redirect) で `-y` が無ければ起動時エラー (exit 2) で止まり、対話待ちフリーズを回避します。

### 例

```
$ photree ~/Downloads/AirDrop ~/Archive/photos
Run import
/Users/you/Downloads/AirDrop ==> /Users/you/Archive/photos

IMG_1234.HEIC ==> 2025/2025-03-14/IMG_1234.HEIC
IMG_1234.AAE  ==> 2025/2025-03-14/IMG_1234.AAE
MOV_5678.mov  ==> 2025/2025-04-01/MOV_5678.mov

3 photos/movies imported (0 skipped as duplicates)
```

```
$ photree -n ~/Downloads/AirDrop ~/Archive/photos    # まず予定を確認
[dry-run] Run import
/Users/you/Downloads/AirDrop ==> /Users/you/Archive/photos

[dry-run] IMG_1234.HEIC -> 2025/2025-03-14/IMG_1234.HEIC
[dry-run] IMG_5678.jpg  -> 2025/2025-03-14/IMG_5678-2.jpg (renamed: collision)
[dry-run] IMG_9999.jpg  -> SKIP (duplicate of existing)

[dry-run] 2 photos/movies would be imported (1 would be skipped as duplicates)
```

```
$ photree -r ~/Pictures/DCIM ~/Archive/photos        # 再帰モードで DCIM 階層を展開
```

## 終了コード

| コード | 意味 |
|-------|------|
| 0 | 成功 (処理 0 件も含む) |
| 1 | 1 ファイル以上の処理失敗 |
| 2 | 引数不正 (source 無い / `source == target` / `source ⊂ target` 等) |
| 130 | SIGINT で中断 (in-flight ファイルは完結済み) |

詳細契約: [specs/001-photo-date-sorter/contracts/cli-contract.md](./specs/001-photo-date-sorter/contracts/cli-contract.md)

## 開発

```
make test         # 全パッケージのテスト
make bench        # パフォーマンスベンチ (>= 1000 files/sec を確認)
make vet          # go vet
make fmt          # gofmt -w
```

仕様書・設計・タスク分解は [specs/001-photo-date-sorter/](./specs/001-photo-date-sorter/) に置いている (spec kit ワークフロー)。

## サポート対象プラットフォーム

- macOS (APFS, HFS+, 外付け exFAT)
- Linux (ext4, xfs, btrfs)

Windows は v1 で未サポート (`os.Rename` と `os.Chtimes` の semantics 差異のため)。

## スコープ外 (将来検討)

- GPS (撮影場所) による振り分け・フォルダ命名
- Google Takeout の `.json` サイドカーとのペアリング
- 実行ログの JSON 出力と `--undo` による取り消し

## License

[MIT License](./LICENSE)
