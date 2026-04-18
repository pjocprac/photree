package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime"
)

// Config はコマンドラインから解釈した実行設定。
// 値は必ず [Parse] を経由して生成する。
type Config struct {
	Source    string
	Target    string
	DryRun    bool
	Verbose   bool
	Jobs      int
	Recursive bool
	Yes       bool // -y / --yes: skip the pre-run confirmation prompt (FR-036)
	Help      bool
}

// ErrHelpRequested は -h / --help が指定されたときに [Parse] が返す哨戒用エラー。
// 呼び出し側はこれを見たら usage を出して exit 0 にすること。
var ErrHelpRequested = errors.New("help requested")

// Parse は args (os.Args[1:] 相当) を解釈して Config を返す。
// -h/--help のときは ErrHelpRequested を返す。
// 位置引数不足・不正なフラグ値は通常のエラーを返す (呼び出し側で exit 2)。
// stderr は usage/エラー出力先として使う (通常 os.Stderr)。
func Parse(progName string, args []string, stderr io.Writer) (*Config, error) {
	fs := flag.NewFlagSet(progName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	// usage は cmd/photree 側で差し替える想定だが、最低限 ContinueOnError 時の自動出力を抑える
	fs.Usage = func() {}

	cfg := &Config{}

	fs.BoolVar(&cfg.DryRun, "n", false, "dry run: do not modify the filesystem")
	fs.BoolVar(&cfg.DryRun, "dry-run", false, "dry run: do not modify the filesystem")
	fs.BoolVar(&cfg.Verbose, "v", false, "verbose output")
	fs.BoolVar(&cfg.Verbose, "verbose", false, "verbose output")
	fs.IntVar(&cfg.Jobs, "j", runtime.NumCPU(), "number of parallel jobs")
	fs.IntVar(&cfg.Jobs, "jobs", runtime.NumCPU(), "number of parallel jobs")
	fs.BoolVar(&cfg.Recursive, "r", false, "recurse into subdirectories")
	fs.BoolVar(&cfg.Recursive, "recursive", false, "recurse into subdirectories")
	fs.BoolVar(&cfg.Yes, "y", false, "skip the pre-run confirmation prompt")
	fs.BoolVar(&cfg.Yes, "yes", false, "skip the pre-run confirmation prompt")
	fs.BoolVar(&cfg.Help, "h", false, "show help")
	fs.BoolVar(&cfg.Help, "help", false, "show help")

	if err := fs.Parse(args); err != nil {
		return nil, fmt.Errorf("parse flags: %w", err)
	}

	if cfg.Help {
		return cfg, ErrHelpRequested
	}

	if cfg.Jobs < 1 {
		return nil, fmt.Errorf("--jobs must be >= 1, got %d", cfg.Jobs)
	}

	pos := fs.Args()
	if len(pos) != 2 {
		return nil, fmt.Errorf("expected exactly two positional arguments (source target), got %d", len(pos))
	}
	cfg.Source = pos[0]
	cfg.Target = pos[1]

	return cfg, nil
}
