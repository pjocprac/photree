# Quickstart — photree

**Phase**: 1
**日付**: 2026-04-18
**対象**: 本機能を実装 / 動作確認するコントリビュータ

---

## 前提環境

- Go 1.22 以上
- macOS または Linux (Apple Silicon / Intel / amd64 / arm64)

確認:

```bash
go version
# go version go1.22+ darwin/arm64 等
```

---

## ビルド

```bash
cd /Users/alpaca/work/photree
go build -o bin/photree ./cmd/photree
```

成果物は `bin/photree` (単一バイナリ、動的リンクなし)。`go build` 成功 = ランタイム依存ゼロ要件を満たす (SC-005)。

---

## 基本的な使い方

```bash
# 振り分け実行
./bin/photree /path/to/source /path/to/target

# 何が起きるかだけ先に見る (-n = --dry-run)
./bin/photree -n /path/to/source /path/to/target

# 詳細ログ (採用された date source を表示)
./bin/photree -v /path/to/source /path/to/target

# 並列度を絞る (遅い外付けドライブ等)
./bin/photree -j 2 /path/to/source /path/to/target

# サブディレクトリを再帰的に走査 (DCIM 階層など)
./bin/photree -r /path/to/source /path/to/target
```

既定値と挙動の詳細: [contracts/cli-contract.md](./contracts/cli-contract.md)

---

## 期待される出力例

### 通常モード

```
Run import
/Users/you/Downloads/inbox ==> /Volumes/archive/photos

IMG_1234.HEIC ==> 2025/2025-03-14/IMG_1234.HEIC
IMG_1234.AAE  ==> 2025/2025-03-14/IMG_1234.AAE
MOV_5678.mov  ==> 2025/2025-04-01/MOV_5678.mov

3 photos/movies imported (0 skipped as duplicates)
```

### dry-run モード

```
[dry-run] Run import
/Users/you/Downloads/inbox ==> /Volumes/archive/photos

[dry-run] IMG_1234.HEIC -> 2025/2025-03-14/IMG_1234.HEIC
[dry-run] IMG_5678.jpg  -> 2025/2025-03-14/IMG_5678-2.jpg (renamed: collision)
[dry-run] IMG_9999.jpg  -> SKIP (duplicate of existing)

[dry-run] 2 photos/movies would be imported (1 would be skipped as duplicates)
```

---

## テスト

### 全テスト実行

```bash
go test ./...
```

### カバレッジ付き

```bash
go test -cover ./...
```

### パーサ単位のテストのみ

```bash
go test ./internal/exif/... ./internal/jpeg/... ./internal/heif/... ./internal/quicktime/... ./internal/pngexif/...
```

### ベンチマーク (パフォーマンス検証)

```bash
go test -bench=. -benchmem ./internal/importer/...
```

目標 (SC-001): ローカル SSD 上 1000 files / 約5GB を1秒以内。ベンチで `Run1000Files` の結果が `1_000_000_000 ns/op` 以下 (= 1秒以下) となることを確認。

### e2e テスト

```bash
go test ./cmd/photree/...
```

`testdata/` に置いた合成サンプル (JPEG・HEIC・MOV) を使い、実コマンドを invoke → 出力と target ディレクトリ状態を検証。

---

## 手動での動作確認シナリオ

### 1. 基本振り分け (US1)

```bash
mkdir -p /tmp/photree-src /tmp/photree-dst
cp ~/Pictures/iPhone/IMG_*.HEIC /tmp/photree-src/
./bin/photree /tmp/photree-src /tmp/photree-dst
ls /tmp/photree-dst/
# 2024/, 2025/ 等が並ぶ
```

### 2. `.AAE` ペアの追従 (US2)

```bash
# IMG_1234.HEIC (編集あり) と IMG_1234.AAE が一緒に動くこと
cp ~/Pictures/iPhone/IMG_1234.HEIC /tmp/photree-src/
cp ~/Pictures/iPhone/IMG_1234.AAE /tmp/photree-src/
./bin/photree /tmp/photree-src /tmp/photree-dst
ls /tmp/photree-dst/2025/2025-03-14/
# IMG_1234.HEIC と IMG_1234.AAE が両方あること
```

### 3. 重複処理 (US3)

```bash
# 同じファイルを再取り込みしても上書きも複製もされないこと
cp ~/Pictures/iPhone/IMG_5678.jpg /tmp/photree-src/
./bin/photree /tmp/photree-src /tmp/photree-dst   # 初回取り込み

cp ~/Pictures/iPhone/IMG_5678.jpg /tmp/photree-src/
./bin/photree /tmp/photree-src /tmp/photree-dst   # 2回目: duplicate 判定

# target 側のファイルは不変、source 側は重複として消える
ls /tmp/photree-src/   # 空
```

### 4. 再帰モード (US6)

```bash
mkdir -p /tmp/photree-src/day1 /tmp/photree-src/day2
cp ~/Pictures/day1/*.jpg /tmp/photree-src/day1/
cp ~/Pictures/day2/*.jpg /tmp/photree-src/day2/

./bin/photree -r /tmp/photree-src /tmp/photree-dst
# 両サブディレクトリ配下のファイルが target 下の日付別フォルダに集約される
```

### 5. SIGINT での中断 (FR-034)

```bash
# 大量ファイルで実行中に Ctrl+C を1回叩く
./bin/photree /tmp/photree-huge-src /tmp/photree-dst
# ^C
# → in-flight ファイルは完結、未着手は中止、サマリに [interrupted] プレフィックス、exit 130
echo $?   # 130
```

---

## 本番導入 (既存 `importphoto` からの乗り換え)

```bash
# 既存の Bash ラッパーを photree に置き換え
mv ~/bin/importphoto ~/bin/importphoto.bak
cp bin/photree ~/bin/photree

# alias で旧名を残す (任意)
alias importphoto='photree'
```

既存アーカイブに対する互換性:
- 旧スクリプトと同じ `YYYY/YYYY-MM-DD/` 階層を使うので、**既存の target ディレクトリにそのまま重ねて使える**。
- ただし旧スクリプトは `exiftool` の File Modification Date を使っていたため、クラウド同期後に取り込んだファイルは実撮影日と違う日付フォルダに入っている可能性がある。気になる場合は `photree -r <既存のアーカイブ> <新しい target>` で再振り分け可能 (同じパスを source/target にすることは FR-001 で禁止されているため、別ディレクトリに抜き直す形になる)。

---

## トラブルシューティング

| 症状 | 原因 | 対処 |
|------|------|------|
| `photree: source and target must not be the same path` | source と target が同一 (FR-001) | 別パスを指定する |
| `photree: source must not be inside target` | source が target の子孫 (FR-001) | source を target の外に移す |
| `<file>: EXIF parse error ...` (stderr) | メタデータ破損。ツール側は mtime にフォールバックして処理続行 | verbose モード (`-v`) で具体的な fallback source を確認 |
| 極端に遅い (files/sec が想定を下回る) | 並列度が I/O ではなく CPU で頭打ち / 外付けドライブが遅い | `-j` で値を調整。遅いドライブでは 2〜4 程度が最速な場合も |
| `Run import` 後に何も表示されず終わる | source に対象ファイルがない (全て隠し or サブディレクトリ配下で `-r` なし) | `-r` を試すか、source を確認 |

---

## 実装進捗の把握

タスク分解は別コマンド:

```
/speckit-tasks
```

これで `tasks.md` が生成され、1PR 単位に落とせる実装タスクが並ぶ。
