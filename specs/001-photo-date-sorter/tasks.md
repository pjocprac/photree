---

description: "photree 実装タスク一覧"
---

# Tasks: photree — 写真・動画の撮影日振り分け CLI

**Input**: Design documents from `/specs/001-photo-date-sorter/`
**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/cli-contract.md, quickstart.md

**Tests**: 本機能は spec の SC-002 / SC-003 / SC-004 / SC-006 / SC-007 がいずれも「テストで検証可能」として書かれているため、各パッケージに `*_test.go` を含めるテスト駆動アプローチを採用する。Go 標準の `testing` パッケージのみ使用。

**Organization**: タスクはユーザーストーリー単位でグループ化。各ストーリーは独立して実装・テスト・デモ可能。

## Format: `[ID] [P?] [Story] Description`

- **[P]**: 並列実行可能 (ファイルが別・依存関係なし)
- **[Story]**: 担当ユーザーストーリー (US1〜US6)
- 各タスクは具体ファイルパスを含む

## Path Conventions

- **Single project** (Go CLI): リポジトリルート直下に `cmd/photree/`、`internal/...`、`testdata/`
- すべて絶対パスまたはリポジトリルート相対

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: リポジトリの初期セットアップ。Go モジュール、ディレクトリ、開発補助。

- [X] T001 `go mod init github.com/pjocprac/photree` を実行し `go.mod` を作成 (Go 1.22 指定)
- [X] T002 `plan.md` の「Source Code」セクションに沿って空ディレクトリ骨格を作成 (`cmd/photree/`, `internal/{exif,jpeg,heif,quicktime,pngexif,capturedate,scanner,mover,importer,cli}/`, `testdata/`)
- [X] T003 [P] `.gitignore` を作成し `bin/`, `*.test`, `*.out`, `.DS_Store` を除外
- [X] T004 [P] `Makefile` を作成し `build` / `test` / `bench` / `vet` / `fmt` ターゲットを定義
- [X] T005 [P] リポジトリルートに `README.md` を作成 (インストール・使い方の雛形。詳細は後続タスクで埋める)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: どの US も着手するために必要な骨組み。CLI フレーム、scanner の基礎、ワーカープール、SIGINT ハンドリング。

**⚠️ CRITICAL**: このフェーズ完了まで、いかなる User Story 実装も着手しない。

- [X] T006 `internal/cli/flags.go` に `Config` 型と `flag.NewFlagSet` ベースのパーサを実装 (位置引数 2 つ、`-h`/`--help` のみ先行実装、`-n`/`-v`/`-j`/`-r` は各 US フェーズで追加)
- [X] T007 `internal/cli/paths.go` に `ResolveAndValidate(source, target string) (resolvedSrc, resolvedDst string, err error)` を実装 — `filepath.Abs` + `filepath.EvalSymlinks`、存在検査、`source == target` 拒否、`source ⊂ target` 拒否 (FR-001)
- [X] T008 [P] `internal/cli/paths_test.go` で相対パス解決・symlink 解決・同一パス拒否・内部包含拒否・存在しないパス拒否のケース検証
- [X] T009 [P] `internal/cli/output.go` に `Output` 構造体を実装 — `sync.Mutex` + `Printf`/`Errorf`、stdout/stderr 別ルート (FR-027, FR-029、行アトミック)
- [X] T010 [P] `internal/cli/output_test.go` で並列書き込み時の行境界保持を検証
- [X] T011 [P] `internal/scanner/media_file.go` に `MediaFile` 型を定義 (data-model.md §1)
- [X] T012 `internal/scanner/scan.go` に非再帰 walker `ScanFlat(resolvedSrc string) ([]*MediaFile, error)` を実装 — 直下のみ、dot-prefix skip、symlink skip (FR-002/003/004 デフォルト)
- [X] T013 [P] `internal/scanner/scan_test.go` で非再帰走査の3ケース検証 (通常ファイル / dot-file skip / symlink skip / subdirectory 無視)
- [X] T014 `internal/importer/summary.go` に `Summary` 型と `Format() string` を実装 (data-model.md §4)
- [X] T015 `internal/importer/signal.go` に SIGINT ハンドラ (`SetupSignalHandler(ctx) (context.Context, cancel)`) を実装 — 1 回目で context cancel、2 回目で `os.Exit(130)` (FR-034)
- [X] T016 [P] `internal/importer/signal_test.go` で 1 回目 SIGINT の context cancel と 2 回目の強制終了を検証 (`exec.Command` で子プロセス起動)
- [X] T017 `internal/importer/worker_pool.go` に固定サイズワーカープール (`channel` + `sync.WaitGroup` + ctx 伝播) を実装
- [X] T018 [P] `internal/importer/worker_pool_test.go` で N 並列 / cancel / エラー伝播を検証
- [X] T019 `cmd/photree/main.go` にスケルトン (flag パース → path 検証 → (未実装の) pipeline 呼び出し → サマリ出力 → exit code) を実装し、引数だけ受けて `0 photos/movies imported (0 skipped as duplicates)` を出す状態にする

**Checkpoint**: Foundation 完成 — 空バイナリとして動き、引数検証・SIGINT・サマリが機能。User Story 実装を並列で着手できる。

---

## Phase 3: User Story 1 - 撮影日でフォルダ振り分け (Priority: P1) 🎯 MVP

**Goal**: source 直下の JPEG / HEIC / MP4 / MOV / PNG / その他ファイルを、埋め込みメタデータの撮影日時 (抽出不能なら mtime) で `<target>/YYYY/YYYY.MM.DD/` に移動する。

**Independent Test**: 撮影日の既知な合成ファイル (JPEG + HEIC + MOV + PNG、各1個ずつ最低) を source に置いて `photree <src> <dst>` を実行し、(a) 各ファイルが正しい日付フォルダに入り、(b) source が空になり、(c) 判定根拠が mtime でなく EXIF/QuickTime メタデータであることを確認する。

### EXIF (TIFF/IFD) 基盤

- [X] T020 [P] [US1] `internal/exif/tiff.go` に TIFF header parser と IFD iterator を実装 (little/big endian、entry count 上限チェック、IFD-0 → Exif SubIFD pointer)
- [X] T021 [P] [US1] `internal/exif/tags.go` に `ParseTimestamp(ifd)` を実装 — `0x9003 DateTimeOriginal`, `0x9004 CreateDate`, `0x9291 SubSecTimeOriginal`, `0x9011 OffsetTimeOriginal` の合成 (SubSecDateTimeOriginal は `DateTimeOriginal + "." + SubSecTimeOriginal + OffsetTimeOriginal` で RFC3339 化)
- [X] T022 [P] [US1] `internal/exif/tiff_test.go` / `tags_test.go` — 合成 TIFF バイト列で 4 タグ抽出、両エンディアン、malformed IFD 打ち切りを検証

### JPEG APP1

- [X] T023 [P] [US1] `internal/jpeg/scan.go` に `ExtractEXIF(r io.Reader) ([]byte, error)` を実装 — SOI 検証 → APP1 (`FFE1`) スキャン → `Exif\0\0` マーカー確認 → TIFF ブロック返却。`io.LimitReader` で 512KB 上限 (FR-009)
- [X] T024 [P] [US1] `internal/jpeg/scan_test.go` — 合成 JPEG で EXIF 抽出・未存在時の `ErrNotFound`・上限到達時の打ち切り

### HEIC / HEIF (ISO BMFF)

- [X] T025 [P] [US1] `internal/heif/bmff.go` に box iterator (`size[4] type[4]` + 64bit size 対応 + FullBox の version/flags 対応) を実装
- [X] T026 [P] [US1] `internal/heif/exif_item.go` に `ExtractEXIF(r io.ReaderAt, size int64) ([]byte, error)` を実装 — `meta` → `iinf` で Exif item ID 特定 → `iloc` で offset/size 取得 → 先頭 4 バイトの `exif_header_offset` skip → TIFF ブロック返却
- [X] T027 [P] [US1] `internal/heif/*_test.go` — 合成 HEIF で box 走査・Exif item 抽出、`iloc` v0/v1 両対応

### QuickTime (MP4 / MOV)

- [X] T028 [P] [US1] `internal/quicktime/box.go` に box ナビゲータを実装 — 先頭 512KB で `moov` を探し、見つからなければ末尾 512KB もスキャン (research.md §4)
- [X] T029 [P] [US1] `internal/quicktime/mvhd.go` に `ParseMvhdCreationTime(box []byte) (time.Time, error)` を実装 — v0 (32bit) / v1 (64bit)、`epoch - 2082844800` で `time.Unix`、`.Local()` 変換
- [X] T030 [P] [US1] `internal/quicktime/ilst.go` に `ParseCreationDate(box []byte) (time.Time, error)` を実装 — `moov/meta/ilst/©day` から RFC3339 文字列を取り出して `time.Parse`
- [X] T031 [P] [US1] `internal/quicktime/*_test.go` — 合成 MOV (先頭 moov / 末尾 moov の両ケース)、v0/v1 mvhd、ilst `©day` 抽出

### PNG eXIf

- [X] T032 [P] [US1] `internal/pngexif/chunk.go` に signature (`89 50 4E 47 0D 0A 1A 0A`) 検証 + チャンク iterator を実装し、`eXIf` チャンクのデータを TIFF ブロックとして返す
- [X] T033 [P] [US1] `internal/pngexif/chunk_test.go` — `eXIf` あり/なし両ケース

### 撮影日解決

- [X] T034 [US1] `internal/capturedate/validate.go` に `IsValid(t time.Time) bool` を実装 (1970-01-01 以降 / now + 24h 以前、FR-006)
- [X] T035 [US1] `internal/capturedate/resolve.go` に `Resolve(mf *scanner.MediaFile) (CaptureDate, error)` を実装 — 拡張子ディスパッチ (.jpg/.heic/.mp4/.mov/.m4v/.png) で該当パーサを呼び、FR-005 の 6 段優先順位チェーンを組む。valid チェックは都度 (T034 使用)。T020-T033 完了が前提。
- [X] T036 [P] [US1] `internal/capturedate/resolve_test.go` — モック抽出結果で優先順位チェーンを検証、全滅時の mtime フォールバック

### 移動

- [X] T037 [US1] `internal/mover/dest.go` に `DestinationSlot` 型と `BuildSlot(targetRoot string, date time.Time, filename string) DestinationSlot` を実装 (FR-011)
- [X] T038 [US1] `internal/mover/move.go` に `Move(src string, dst string) error` を実装 — `os.Rename` → `EXDEV` なら `crossFSMove` (open → `io.Copy` → `Sync` → `Close` → `os.Chtimes` で src.mtime 復元 → `os.Remove(src)`)、途中失敗で `os.Remove(dst)` (FR-014, FR-015, FR-035)
- [X] T039 [P] [US1] `internal/mover/move_test.go` — `t.TempDir` 同一 FS ケース、`t.TempDir` + 別 FS シミュレーション (rename エラー注入) ケース、mtime 保持検証

### Pipeline 統合

- [X] T040 [US1] `internal/importer/worker.go` に 1 ファイル処理ルーチン (scanner.MediaFile → capturedate.Resolve → mover.BuildSlot → MkdirAll → mover.Move → Result 返却) を実装
- [X] T041 [US1] `internal/importer/pipeline.go` に `Run(ctx, cfg, output) (Summary, error)` を実装 — scanner.ScanFlat → worker pool で T040 を並列実行 → Result 集約 → Summary 返却
- [X] T042 [US1] `cmd/photree/main.go` を更新して T041 を呼び、US1 機能が動く「動くバイナリ」にする
- [X] T043 [US1] `internal/cli/output.go` のヘッダ出力 (`Run import\n<src> ==> <dst>\n\n`)、per-file 行 (`<name> ==> <YYYY>/<YYYY.MM.DD>/<name>`)、通常サマリを確定 (FR-027)
- [X] T044 [P] [US1] `cmd/photree/e2e_us1_test.go` — `t.TempDir` に合成 JPEG/HEIC/MOV/PNG を書いて実バイナリ相当 (`main.run` 直接呼び出し) を走らせ、target 状態 + stdout 出力を検証

**Checkpoint**: US1 単体で MVP 成立。撮影日で振り分けができる。`.AAE` も衝突も dry-run もまだだが、中核価値は出荷可能。

---

## Phase 4: User Story 2 - `.AAE` ペアリング (Priority: P1)

**Goal**: iPhone 編集情報 `.AAE` をペア画像と同じ日付フォルダへ移動する。

**Independent Test**: 撮影日既知の `IMG_1234.HEIC` と `IMG_1234.AAE` を source に置いて `photree` を実行し、両方が同じ `<target>/YYYY/YYYY.MM.DD/` に収まることを確認。ペアなし `.AAE` は自身の mtime にフォールバック。

- [ ] T045 [US2] `internal/scanner/aae.go` に `PairAAE(files []*MediaFile)` を実装 — 同じ親ディレクトリ内で、AAE でないファイルを stem 小文字でマップ化し、AAE エントリの `Pair` を設定 (FR-016)
- [ ] T046 [US2] `internal/scanner/scan.go` の走査結果に対し T045 を pre-scan として呼ぶフローを追加 (pipeline 側から scanner にまとめる)
- [ ] T047 [US2] `internal/importer/worker.go` を更新 — `IsAAE && Pair != nil` なら `Pair` の CaptureDate を借用して同じ DestinationSlot を構築。`Pair == nil` の孤立 `.AAE` は mtime にフォールバック (FR-017)
- [ ] T048 [P] [US2] `internal/scanner/aae_test.go` — 画像+AAE ペア / 孤立 AAE / 大文字小文字違い (`IMG_1234.HEIC` vs `img_1234.aae`) / 同一ステムで拡張子違いの画像2つあるケース
- [ ] T049 [P] [US2] `cmd/photree/e2e_us2_test.go` — US2 の acceptance scenarios 3 本を e2e で検証

**Checkpoint**: US1 + US2 = iPhone ダンプに対応できる実用ラインに到達。

---

## Phase 5: User Story 3 - 重複・衝突処理 (Priority: P1)

**Goal**: 宛先に既存ファイルがあるとき、byte-identical なら source 削除、別内容なら `-N` サフィックスでリネーム保存。

**Independent Test**: target に `<target>/2025/2025.03.14/IMG_1234.jpg` をプリセットし、(1) byte-identical な `IMG_1234.jpg` を取り込む → source 削除・target 不変、(2) 同名別内容の `IMG_1234.jpg` を取り込む → `IMG_1234-2.jpg` に保存。

- [ ] T050 [P] [US3] `internal/mover/hash.go` に `AreIdentical(pathA, pathB string, size int64) (bool, error)` を実装 — サイズ短絡 → SHA-256 ストリーミング両並行 (research.md §7)
- [ ] T051 [P] [US3] `internal/mover/hash_test.go` — 同一内容 / サイズ違い / 同サイズ別内容 のケース
- [ ] T052 [US3] `internal/mover/collision.go` に `CollisionResolver` (per-dir mutex + byDir map) を実装 — `AllocateName(dir, stem, ext, incomingPath, size)` で (a) 衝突なし → 元名、(b) byte-identical → `("", true, nil)` = dup、(c) 異内容 → `-N` の最小 N を返す (FR-019/020/021/022、data-model.md §5)
- [ ] T053 [P] [US3] `internal/mover/collision_test.go` — 衝突なし / dup / `-2` 新規 / `-2,-3,-4` 連鎖 / 並列同ディレクトリの直列化検証
- [ ] T054 [US3] `internal/importer/result.go` に `Outcome` 型 (`Moved`/`Renamed`/`SkippedDup`/`Failed`) と `Result` 構造体を追加し、`Summary` 集計を更新 (data-model.md §4)
- [ ] T055 [US3] `internal/importer/worker.go` を更新 — `MkdirAll` 後に `CollisionResolver.AllocateName` を呼び、結果で (a) move 通常、(b) source 削除、(c) rename 移動 を分岐
- [ ] T056 [US3] `internal/cli/output.go` の per-file フォーマットを拡張 — `(renamed: collision)` / `SKIP (duplicate of existing)` を出せるように (FR-027、contract §出力契約)
- [ ] T057 [P] [US3] `cmd/photree/e2e_us3_test.go` — US3 の acceptance scenarios 3 本 (特に `-2,-3,-4` 連鎖) + SC-004 の「既存 target 不変」検証

**Checkpoint**: US1 + US2 + US3 = 仕様 P1 すべて達成。アーカイブツールとして本番運用可能。

---

## Phase 6: User Story 4 - `--dry-run` (Priority: P2)

**Goal**: ファイルシステムを変更せず、何が起きるかだけ出力する。

**Independent Test**: `photree --dry-run` 実行前後で source/target のディレクトリツリーが `tar` + SHA-256 でバイト一致すること (SC-006) を確認。

- [ ] T058 [US4] `internal/cli/flags.go` に `-n`/`--dry-run` を追加し `Config.DryRun` に反映 (FR-023)
- [ ] T059 [US4] `internal/importer/worker.go` を更新 — `cfg.DryRun == true` の場合、`MkdirAll`・`mover.Move`・`os.Remove` を一切呼ばず、collision 判定だけはハッシュで実施 (target は変更しない、read のみ) → Outcome を決定して Result 返却
- [ ] T060 [US4] `internal/cli/output.go` の dry-run プレフィックス (`[dry-run] Run import`、`[dry-run] <name> -> <dst>`、`[dry-run] <moved> photos/movies would be imported (<dup> would be skipped as duplicates)`) を実装 (FR-028、contract §dry-run モード)
- [ ] T061 [P] [US4] `cmd/photree/e2e_us4_test.go` — US4 acceptance + SC-006 (source と target のディレクトリツリーの tar.sha256 が実行前後で不変)

**Checkpoint**: US4 完成。取り込み前プレビューが可能。

---

## Phase 7: User Story 5 - `-v` / `-j` / `-h` (Priority: P3)

**Goal**: verbose / 並列度 / help の CLI オプションを提供する。

**Independent Test**: `photree -v` で per-file 行に `[SubSecDateTimeOriginal]` 等の date source が付くこと、`photree -j 1` で並列度 1 になり出力が入力順に安定すること、`photree -h` が usage を出して exit 0 すること。

- [ ] T062 [US5] `internal/cli/flags.go` に `-v`/`--verbose`、`-j N`/`--jobs N` (既定 `runtime.NumCPU()`)、および既に foundational で実装済みの `-h`/`--help` を最終化 (FR-024/025/026)
- [ ] T063 [US5] `internal/cli/flags.go` で `Jobs < 1` のときエラーで exit 2 とする検証を追加
- [ ] T064 [US5] `internal/importer/worker.go` / `pipeline.go` を更新 — `cfg.Verbose == true` のとき per-file 行末尾に ` [<CaptureDate.Source>]` (例: `[SubSecDateTimeOriginal]`, `[mvhd]`, `[mtime]`) を追記
- [ ] T065 [US5] `cmd/photree/usage.go` に usage 文字列 (contracts/cli-contract.md の Usage / Options / Exit Codes セクションを Go 文字列リテラル化) を定義し、`-h` 受信時に出力
- [ ] T066 [P] [US5] `internal/cli/flags_test.go` — デフォルト値、-j 0 / -j -1 の拒否、-v フラグ、-h フラグの検証
- [ ] T067 [P] [US5] `cmd/photree/e2e_us5_test.go` — US5 acceptance 3 本 (verbose 出力 / -j 1 入力順 / -h usage + exit 0)

**Checkpoint**: P3 機能完備。

---

## Phase 8: User Story 6 - `-r` 再帰モード (Priority: P2)

**Goal**: `-r` 指定時、source を無制限深度で走査。dot-dirs / macOS パッケージ / symlink dir / target-within-source は除外。

**Independent Test**: ネストした source (2+ 階層) に `.photoslibrary` ダミー混在。`photree -r` で全階層の eligible ファイルが target に集約される一方、`.photoslibrary` 中身は不変。`photree` (無 `-r`) だとネスト配下は不変。

- [ ] T068 [US6] `internal/cli/flags.go` に `-r`/`--recursive` を追加し `Config.Recursive` に反映 (FR-032)
- [ ] T069 [P] [US6] `internal/scanner/exclude.go` に macOS パッケージ拡張子定数 (`.photoslibrary`, `.app`, `.bundle`, `.framework`, `.aplibrary`, `.pkg`) と `IsPackageDir(name string) bool` を実装 (FR-033b)
- [ ] T070 [US6] `internal/scanner/scan.go` に `ScanRecursive(resolvedSrc, resolvedDst string) ([]*MediaFile, error)` を実装 — `filepath.WalkDir` ベース、skip 条件: (a) dot-dir、(b) `IsPackageDir`、(c) symlink dir (`os.Lstat` で判定)、(d) 現在のパスが `resolvedDst` と等しいか子孫 (FR-033)
- [ ] T071 [US6] `internal/importer/pipeline.go` を更新 — `cfg.Recursive` で `ScanFlat` と `ScanRecursive` を切り替え。AAE pre-scan (T045) は各親ディレクトリ単位で集計し、別サブディレクトリ間の誤ペアリングを防ぐ (FR-016)
- [ ] T072 [P] [US6] `internal/scanner/recursive_test.go` — ネスト走査 / dot-dir skip / `.photoslibrary` skip / symlink dir skip / target-within-source cycle 回避
- [ ] T073 [P] [US6] `internal/scanner/aae_test.go` に再帰モードの per-directory pairing ケース追加 (別サブディレクトリで同一 stem の画像があってもペアリングしない)
- [ ] T074 [P] [US6] `cmd/photree/e2e_us6_test.go` — US6 acceptance 5 本 (ネスト移動 / `-r` なしでの無変化 / `.photoslibrary` 保護 / cycle 回避 / 空ディレクトリ残存)

**Checkpoint**: 全 6 ストーリー独立に動作。v1 機能要件完成。

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: パフォーマンス検証、ドキュメント最終化、成功基準 (SC-001〜SC-007) の数値的達成確認。

- [ ] T075 [P] `internal/importer/bench_test.go` に `BenchmarkRun1000Files` を追加 — 1000 個の合成ファイルを `t.TempDir` に生成し、1 秒以内に完走 (≥ 1000 files/sec) を検証 (SC-001)
- [ ] T076 [P] `internal/importer/memory_test.go` に `TestMemoryUnder200MB` を追加 — 10,000 個の合成ファイルを生成し、`runtime.ReadMemStats` で Sys ≤ 200MB を確認 (SC-007)
- [ ] T077 [P] `cmd/photree/sandbox_test.go` で `exec.Command` にサニタイズ済み PATH (`exiftool` 無)、空 `LD_LIBRARY_PATH` を設定して実バイナリを起動、正常動作することを検証 (SC-005)
- [ ] T078 [P] `README.md` を quickstart.md を元に仕上げる — Installation / Build / Usage / Examples / License を含む。ただし quickstart.md は開発者向けに残し、README.md はユーザー向けの軽量版にする
- [ ] T079 quickstart.md の手動検証シナリオ 5 本 (Basic / AAE / Duplicate / Recursive / SIGINT) を実機で1回通す
- [ ] T080 [P] エラーメッセージの再レビュー — contract §エラー行フォーマット に合わせて `cmd/photree/e2e_*.go` が期待する文字列と一致しているか横断確認
- [ ] T081 [P] `go vet ./...`、`gofmt -d .` で警告ゼロを確認
- [ ] T082 [P] `golangci-lint run ./...` でクリーン確認 (任意ツールだが導入済みなら実行)
- [ ] T083 CLAUDE.md を実装完了状態に合わせて更新 (実在パッケージ一覧・主要エントリポイントの追記)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: 依存なし。最初に着手。
- **Foundational (Phase 2)**: Setup 完了後。全 US を blocking。
- **User Stories (Phase 3+)**: Foundational 完了後、優先度順または並列。
  - Phase 3 (US1, P1) = MVP。最優先。
  - Phase 4 (US2, P1) = US1 に薄く依存 (scanner.MediaFile を使うが、US1 の AAE 無視分岐を拡張する形)。
  - Phase 5 (US3, P1) = US1 の mover/importer を拡張。US2 の後でも前でも可。
  - Phase 6 (US4, P2) = US1 の worker/output に dry-run 分岐を追加。US1 完成後に着手するのがクリーン。
  - Phase 7 (US5, P3) = US1 の output / importer を拡張。
  - Phase 8 (US6, P2) = scanner を再帰対応。AAE pairing (US2) と相互作用するので US2 完成後が望ましい。
- **Polish (Phase 9)**: 対象 US 完了後。

### User Story Dependencies

- **US1 (P1)**: Foundational 完了で着手可。独立。
- **US2 (P1)**: US1 の scanner / importer が存在する前提。US1 完成後に着手がスムーズ (scanner.MediaFile と pipeline を拡張)。
- **US3 (P1)**: US1 の mover が存在する前提。US1 完成後に着手。US2 とは独立で並列可能。
- **US4 (P2)**: US1/US2/US3 のいずれか1つ以上が動いている前提 (dry-run する対象が必要)。最小では US1 完成後から着手可能。
- **US5 (P3)**: US1 完成後。US4 / US6 とは独立。
- **US6 (P2)**: US1 / US2 完成後 (scanner 拡張 + AAE pre-scan の per-directory 化)。US3 / US4 / US5 とは独立に作業可能。

### Within Each User Story

- テストは実装と同時またはわずかに先行 (テストデータを書いてから実装、が Go 的に自然)。各パッケージの `*_test.go` がその順
- Parser (exif/jpeg/heif/quicktime/pngexif) → capturedate (合成) → mover (移動) → importer (オーケストレーション)
- `[P]` のついた同パッケージ内タスクは互いにブロックしないもの。

### Parallel Opportunities

- **Phase 1**: T003, T004, T005 全て並列可。
- **Phase 2**: T008, T009, T010, T011, T013, T016, T018 が並列可。T012 は T011 に、T017 は T014 に直列依存。
- **Phase 3 (US1)**: **パーサ層 (T020〜T033) はすべて並列実装可能**。各パッケージが独立しているため、6 〜 7 並列がピーク。capturedate (T034〜T036) はパーサ層 `完了後`、mover (T037〜T039) はパーサと独立並列、importer 統合 (T040〜T044) は両方の完了後。
- **Phase 4 (US2)**: T045〜T047 は scanner → importer の直列、T048/T049 (テスト) は並列可。
- **Phase 5 (US3)**: T050, T051 (hash) と T052, T053 (collision) は並列、T054〜T057 は直列。
- **Phase 6〜8**: 各 US 内のテスト `[P]` はすべて並列可。
- **Phase 9**: T075, T076, T077, T078, T080, T081, T082 が並列可。

---

## Parallel Example: User Story 1 (Phase 3)

```bash
# パーサ層をまとめて並列着手 (6 〜 7 開発者 or Agent タスク並列が可能):
Task: "T020 EXIF TIFF IFD iterator を internal/exif/tiff.go に実装"
Task: "T021 EXIF タグ抽出を internal/exif/tags.go に実装"
Task: "T023 JPEG APP1 スキャナを internal/jpeg/scan.go に実装"
Task: "T025 HEIF ISO BMFF box iterator を internal/heif/bmff.go に実装"
Task: "T026 HEIF Exif item 抽出を internal/heif/exif_item.go に実装"
Task: "T028 QuickTime box ナビゲータを internal/quicktime/box.go に実装"
Task: "T029 mvhd creation_time パーサを internal/quicktime/mvhd.go に実装"
Task: "T030 ilst ©day 抽出を internal/quicktime/ilst.go に実装"
Task: "T032 PNG eXIf チャンク iterator を internal/pngexif/chunk.go に実装"

# パーサ層完了後、以下3本を並列に:
Task: "T035 capturedate.Resolve 優先順位チェーンを internal/capturedate/resolve.go に実装"
Task: "T037 DestinationSlot を internal/mover/dest.go に実装"
Task: "T038 Move (rename + cross-fs copy) を internal/mover/move.go に実装"

# 全部完了後、統合:
Task: "T040 worker ルーチンを internal/importer/worker.go に実装"
Task: "T041 Run pipeline を internal/importer/pipeline.go に実装"
Task: "T042 cmd/photree/main.go を結線"
```

---

## Implementation Strategy

### MVP First (US1 のみ)

1. **Phase 1 (Setup)** を完了 — go.mod、ディレクトリ、`.gitignore`
2. **Phase 2 (Foundational)** を完了 — CLI 骨格、scanner 非再帰、pipeline スケルトン、SIGINT。ここで「引数を受け取って何もせず 0 件サマリを出すバイナリ」が動く
3. **Phase 3 (US1)** を完了 — パーサ層を並列実装 → capturedate → mover → 統合
4. **STOP & VALIDATE**: quickstart.md のシナリオ 1 を手動実行、e2e テスト通過を確認
5. この時点で **MVP 出荷可能**。旧シェルスクリプト置換としての最低ラインに到達

### Incremental Delivery

1. Setup + Foundational = 基盤完成
2. US1 完了 → **MVP リリース** (撮影日振り分けができる)
3. US2 追加 → iPhone ダンプ対応 (AAE ペアが動く)
4. US3 追加 → 再実行安全性 (冪等性・衝突回避)
5. US4 追加 → dry-run プレビュー
6. US6 追加 → 再帰モード (DCIM 階層対応)
7. US5 追加 → verbose / jobs / help の仕上げ
8. Polish (Phase 9) で SC 達成確認とドキュメント

### Parallel Team Strategy

複数開発者の場合:

1. 全員で Phase 1 + Phase 2 を同期完了
2. Foundational 完了後、US1 パーサ層 (T020〜T033) を最大 9 並列。ここで最も並列度が出る
3. US1 統合後:
    - 担当 A: US2 (`.AAE` ペアリング)
    - 担当 B: US3 (衝突・重複)
    - 担当 C: US4 (dry-run)
4. US2 + US3 + US4 マージ後:
    - 担当 A: US6 (再帰)
    - 担当 B: US5 (verbose/jobs/help)
5. Polish フェーズは全員で分担

---

## Notes

- [P] = 別ファイル・未完了依存なし
- [Story] = 担当 US (トレーサビリティ)
- 各 US は独立に完成・検証・デモ可能
- テストは実装とセットで書く (Go の `*_test.go` 同一パッケージ規約)
- 各タスクまたは論理グループ完了時にコミット
- Checkpoint で US 独立性を検証
- Avoid: vague tasks、同一ファイル競合、story 独立性を損なう cross-story 依存

**Total tasks**: 83
**Per story**: Setup 5 / Foundational 14 / US1 25 / US2 5 / US3 8 / US4 4 / US5 6 / US6 7 / Polish 9
