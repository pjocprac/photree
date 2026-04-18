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
	Yes       bool   // -y / --yes: skip the pre-run confirmation prompt (FR-036)
	Quiet     bool   // -q / --quiet: suppress per-file lines (FR-039)
	Copy      bool   // --copy: copy instead of move, preserves source (FR-040)
	GroupBy   string // --group-by: day | month | year (FR-041)
	Progress  bool   // --progress: show progress bar on stderr (TTY only, FR-043)
	Version   bool   // -V / --version: show version and exit (FR-038)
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
	fs.BoolVar(&cfg.Quiet, "q", false, "suppress per-file output (keep header and summary)")
	fs.BoolVar(&cfg.Quiet, "quiet", false, "suppress per-file output (keep header and summary)")
	fs.BoolVar(&cfg.Copy, "copy", false, "copy files instead of moving (source is preserved)")
	fs.StringVar(&cfg.GroupBy, "group-by", "day", "destination granularity: day|month|year")
	fs.BoolVar(&cfg.Progress, "progress", false, "show progress bar on stderr (TTY only)")
	fs.BoolVar(&cfg.Version, "V", false, "show version and exit")
	fs.BoolVar(&cfg.Version, "version", false, "show version and exit")
	fs.BoolVar(&cfg.Help, "h", false, "show help")
	fs.BoolVar(&cfg.Help, "help", false, "show help")

	if err := fs.Parse(args); err != nil {
		return nil, fmt.Errorf("parse flags: %w", err)
	}

	if cfg.Help {
		return cfg, ErrHelpRequested
	}
	if cfg.Version {
		// 位置引数無しでも OK。呼び出し側で早期 return する想定。
		return cfg, nil
	}

	if cfg.Jobs < 1 {
		return nil, fmt.Errorf("--jobs must be >= 1, got %d", cfg.Jobs)
	}
	switch cfg.GroupBy {
	case "", "day", "month", "year":
		// ok
	default:
		return nil, fmt.Errorf("--group-by must be one of day|month|year, got %q", cfg.GroupBy)
	}

	pos := fs.Args()
	if len(pos) != 2 {
		return nil, fmt.Errorf("expected exactly two positional arguments (source target), got %d", len(pos))
	}
	cfg.Source = pos[0]
	cfg.Target = pos[1]

	return cfg, nil
}
