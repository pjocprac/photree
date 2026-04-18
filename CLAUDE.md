# photree Development Guidelines

Auto-generated from all feature plans. Last updated: 2026-04-18

## Active Technologies

- Go 1.22+ (最新 stable。stdlib-only 縛り) + なし (標準ライブラリのみ。`encoding/binary`, `io`, `os`, `path/filepath`, `crypto/sha256`, `sync`, `context`, `os/signal`, `flag`, `runtime`, `golang.org/x/sync/errgroup` は stdlib ではなく `x/sync` なので **不使用** とし、自作ワーカープールで代替) (001-photo-date-sorter)

## Project Structure

```text
src/
tests/
```

## Commands

# Add commands for Go 1.22+ (最新 stable。stdlib-only 縛り)

## Code Style

Go 1.22+ (最新 stable。stdlib-only 縛り): Follow standard conventions

## Recent Changes

- 001-photo-date-sorter: Added Go 1.22+ (最新 stable。stdlib-only 縛り) + なし (標準ライブラリのみ。`encoding/binary`, `io`, `os`, `path/filepath`, `crypto/sha256`, `sync`, `context`, `os/signal`, `flag`, `runtime`, `golang.org/x/sync/errgroup` は stdlib ではなく `x/sync` なので **不使用** とし、自作ワーカープールで代替)

<!-- MANUAL ADDITIONS START -->
<!-- MANUAL ADDITIONS END -->
