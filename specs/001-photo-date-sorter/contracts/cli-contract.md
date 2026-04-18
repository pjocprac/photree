# CLI Contract — photree

**Phase**: 1
**日付**: 2026-04-18
**位置付け**: `photree` コマンドがユーザー (および呼び出し元スクリプト) に対して約束する外部インターフェース。ここに書かれた挙動が壊れる変更は破壊的変更。

---

## Usage

```
photree [options] <source_dir> <target_dir>
```

### 位置引数

| 名前 | 必須 | 説明 |
|------|------|------|
| `source_dir` | Yes | 取り込み元。存在するディレクトリ。相対パスは CWD 基準で解決。シンボリックリンクは正準パスまで辿る。 |
| `target_dir` | Yes | 取り込み先。存在する必要はない — 最も近い既存祖先ディレクトリさえ辿れれば、未存在階層は実行前確認 (FR-036/037) のうえ `MkdirAll` で作成される。`YYYY/` と `YYYY-MM-DD/` サブディレクトリも自動作成される。 |

### オプション

| 短縮 | 長い形式 | 型 | 既定値 | 説明 | FR 参照 |
|------|----------|-----|--------|------|---------|
| `-n` | `--dry-run` | bool | false | ファイルシステムを一切変更せず、予定アクションのみ出力 | FR-023 |
| `-v` | `--verbose` | bool | false | 各ファイル行に採用された date source を追記 | FR-024 |
| `-j N` | `--jobs N` | int | `runtime.NumCPU()` | 並列処理数 (1 以上) | FR-025 |
| `-r` | `--recursive` | bool | false | サブディレクトリを再帰的に走査 | FR-032 |
| `-y` | `--yes` | bool | false | 実行前の `[Y/n]` 確認をスキップする (CI/スクリプト用) | FR-036 |
| `-q` | `--quiet` | bool | false | per-file 行を抑止 (ヘッダ・サマリは維持) | FR-039 |
| | `--copy` | bool | false | source を残して複製する (通常は move) | FR-040 |
| | `--group-by` | string | `day` | 宛先の粒度 (`day` / `month` / `year`) | FR-041 |
| | `--progress` | bool | false | stderr に進捗行を描画 (TTY のみ、非 TTY では無視) | FR-043 |
| `-V` | `--version` | bool | false | version 情報を表示して exit 0 | FR-038 |
| `-h` | `--help` | bool | false | usage を表示して exit 0 | FR-026 |

---

## Exit Codes

| コード | 意味 | 参照 |
|--------|------|------|
| `0` | 全ファイル成功 (または重複 skip で終了)、あるいは `-h` で usage 表示 | FR-030 |
| `1` | 1 ファイル以上の処理失敗、または予期しない内部エラー | FR-031 |
| `2` | 引数不正 (source/target 欠落・存在しない・`source ⊆ target` 違反など) | FR-031 |
| `130` | SIGINT によるグレースフル終了 (in-flight ファイルは完結) | FR-034 |

---

## 実行前確認 (FR-036/037)

`--dry-run` でも `--yes` でもない場合、パイプライン開始前に stdout へ次の形式で確認プロンプトを出す。

**target が既存**:
```
Run import:
  from: /Users/you/Downloads/AirDrop
  to:   /Users/you/Archive/photos
Proceed? [Y/n] 
```

**target が未存在** (最も近い既存祖先までは辿れる場合):
```
Run import:
  from: /Users/you/Downloads/AirDrop
  to:   /Users/you/Archive/2025/new-import
                           ^^^^^^^^^^^^^^^ to create
Proceed and create missing directories? [Y/n] 
```

- Enter (空応答) で Yes、`y`/`yes`/`n`/`no` を受け付ける (大文字小文字無視)。
- `n` を選ぶと `Aborted.` を出して exit 0 (エラーではない)。
- `--yes` で確認を省略。
- 非 TTY (`stdin` がファイル/pipe/redirect) かつ `--yes` なしは、対話待ちフリーズ防止のため exit 2 で拒否。

## 出力契約

### 通常モード (非 `--dry-run`)

**ヘッダ** (stdout、3 行):
```
Run import
<resolved source abs path> ==> <resolved target abs path>
<空行>
```

**Per-file 行** (stdout、成功1件ごとに1行。並列時は完了順、行アトミック):
```
<filename> ==> <YYYY>/<YYYY-MM-DD>/<final-filename>
```

`-v` 付きの場合は末尾に `[<source>]` を追記 (例: `[SubSecDateTimeOriginal]`, `[mvhd]`, `[mtime]`)。

**衝突リネーム時**:
```
<filename> ==> <YYYY>/<YYYY-MM-DD>/<stem>-N<ext> (renamed: collision)
```

**重複スキップ時**:
```
<filename> ==> SKIP (duplicate of existing)
```

**エラー時** (stderr、該当ファイルのみ):
```
<filename>: <error message>
```

**サマリ** (stdout、実行末尾に1行):
```
<moved-count> photos/movies imported (<dup-count> skipped as duplicates)
```

SIGINT で中断された場合は先頭に `[interrupted] ` を付加:
```
[interrupted] <moved-count> photos/movies imported (<dup-count> skipped as duplicates)
```

### dry-run モード (`-n` / `--dry-run`)

ヘッダは通常モードと同じ (ただし "Run import" は `[dry-run] Run import` に変更)。Per-file 行は `[dry-run]` プレフィックスを付け、実アクションは発生しない:

```
[dry-run] <filename> -> <YYYY>/<YYYY-MM-DD>/<final-filename>
[dry-run] <filename> -> <YYYY>/<YYYY-MM-DD>/<stem>-N<ext> (renamed: collision)
[dry-run] <filename> -> SKIP (duplicate of existing)
```

サマリも同じ prefix:
```
[dry-run] <moved-count> photos/movies would be imported (<dup-count> would be skipped as duplicates)
```

---

## エラー行フォーマット (stderr)

1 行 1 エラー。末尾改行あり。

```
<filename>: <short human-readable reason>
```

例:
```
IMG_1234.jpg: failed to create target directory /target/2025/2025-03-14: permission denied
broken.heic: EXIF parse error at offset 1024: malformed IFD
```

起動時エラー (source/target 検証 or flag パース失敗) は以下のフォーマット:

```
photree: <error>
<usage 行>
```

その後 exit 2。

---

## 挙動契約 (Behavioral Contract)

### 冪等性 (SC-003)

- 同じ source/target に対して `photree` を繰り返し実行しても、target 側のファイル内容は不変。source が空になるだけ (重複 skip 経路)。
- `--dry-run` は source も target も一切変更しない (バイト単位で不変、SC-006)。

### 順序と並列性

- 並列実行 (`-j N` で `N > 1`) 時、per-file 行の出力順序は非決定的 (完了順)。
- 各行は行単位でアトミック。stdout/stderr 上でワーカーの出力が文字単位で混ざることはない。
- 入力順の安定出力が必要なクライアントは `-j 1` を指定すること。

### 安全性

- 移動は atomic (同一 FS) または crash-safe (跨 FS で copy+fsync+chtimes+delete)。部分的な半移動ファイルが target に残存することはない (SC-004)。
- 既存の target ファイルが上書きされることはない (FR-021 の suffix rename で回避)。
- source/target が同一パス、または source が target の内側にあるケースは起動時に拒否 (exit 2)。

### 走査範囲

- 既定は source 直下のみ。`.` で始まるファイル・ディレクトリ、シンボリックリンクは常にスキップ。
- `-r` 指定時は無制限深度。ただし以下は走査対象外 (FR-033):
  - `.` で始まるディレクトリ
  - macOS パッケージ (`.photoslibrary`, `.app`, `.bundle`, `.framework`, `.aplibrary`, `.pkg` で終わるディレクトリ)
  - シンボリックリンクディレクトリ
  - target ディレクトリが source 配下にある場合の target サブツリー

---

## サポート対象 FS

- macOS (APFS, HFS+, exFAT 経由の外付け SSD)
- Linux (ext4, xfs, btrfs)
- Windows は v1 でサポート対象外 (ビルドは可能だが挙動は保証しない。`os.Rename` と `os.Chtimes` の semantics が異なる)

---

## 非契約 (変更し得るもの)

以下は v1 で "実装上こうなっている" が、将来変更する権利を留保する。クライアントコードが依存すべきでない。

- エラーメッセージの具体的な文字列 (日本語化・多言語化の可能性あり)
- 並列スケジューラの内部挙動 (ワーカー間のタスク分配方式)
- ログ行のタイムスタンプ付加 (現状なし、将来付けるかも)
- SHA-256 → 別ハッシュアルゴへの変更 (byte-identity が保てる限り)
