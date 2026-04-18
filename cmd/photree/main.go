// Command photree は写真・動画を撮影日で YYYY/YYYY-MM-DD/ 階層に振り分ける CLI。
//
// 詳細仕様は specs/001-photo-date-sorter/ を参照。
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/pjocprac/photree/internal/cli"
	"github.com/pjocprac/photree/internal/importer"
)

const usageText = `Usage: photree [options] <source_dir> <target_dir>

Sort photos and videos by capture date into <target_dir>/YYYY/YYYY-MM-DD/.

Options:
  -n, --dry-run        Show planned actions without modifying the filesystem
  -v, --verbose        Print which date source was used for each file
  -j, --jobs N         Parallel workers (default: number of logical CPUs)
  -r, --recursive      Recurse into subdirectories
  -h, --help           Show this help

Exit codes:
   0  success (including zero files)
   1  one or more files failed to process
   2  invalid invocation (missing args, source == target, etc.)
 130  interrupted (SIGINT)
`

func main() {
	os.Exit(run(os.Args[0], os.Args[1:], os.Stdout, os.Stderr))
}

// run は main から独立して呼べるエントリポイント。
// テストから *bytes.Buffer を渡して挙動を検証できる。
func run(progName string, args []string, stdout, stderr io.Writer) int {
	out := cli.NewWithWriters(stdout, stderr)

	cfg, err := cli.Parse(progName, args, stderr)
	if err != nil {
		if errors.Is(err, cli.ErrHelpRequested) {
			fmt.Fprint(stdout, usageText)
			return 0
		}
		fmt.Fprintf(stderr, "photree: %s\n%s", err.Error(), usageText)
		return 2
	}

	resolvedSrc, resolvedDst, err := cli.ResolveAndValidate(cfg.Source, cfg.Target)
	if err != nil {
		fmt.Fprintf(stderr, "photree: %s\n", err.Error())
		return 2
	}

	// SIGINT handling (FR-034)。
	ctx, stop := importer.SetupSignalHandler(context.Background())
	defer stop()

	// ヘッダ (FR-027)
	if cfg.DryRun {
		out.Printf("[dry-run] Run import\n")
	} else {
		out.Printf("Run import\n")
	}
	out.Printf("%s ==> %s\n\n", resolvedSrc, resolvedDst)

	runCfg := importer.RunConfig{
		Source:    resolvedSrc,
		Target:    resolvedDst,
		Jobs:      cfg.Jobs,
		DryRun:    cfg.DryRun,
		Verbose:   cfg.Verbose,
		Recursive: cfg.Recursive,
	}
	summary, runErr := importer.Run(ctx, runCfg, out)
	out.Println(summary.FormatLine())

	switch {
	case summary.Interrupted:
		return 130
	case runErr != nil, summary.Failed > 0:
		return 1
	}
	return 0
}
