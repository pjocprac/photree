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
  -y, --yes            Skip the pre-run confirmation prompt
  -h, --help           Show this help

Exit codes:
   0  success (including zero files, or user declined prompt)
   1  one or more files failed to process
   2  invalid invocation (missing args, source == target, etc.)
 130  interrupted (SIGINT)
`

func main() {
	os.Exit(run(os.Args[0], os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run は main から独立して呼べるエントリポイント。
// テストから *bytes.Buffer を渡して挙動を検証できる。
func run(progName string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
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

	resolvedSrc, err := cli.ResolveSource(cfg.Source)
	if err != nil {
		fmt.Fprintf(stderr, "photree: %s\n", err.Error())
		return 2
	}
	targetRes, err := cli.ResolveTarget(cfg.Target)
	if err != nil {
		fmt.Fprintf(stderr, "photree: %s\n", err.Error())
		return 2
	}
	if err := cli.ValidateRelation(resolvedSrc, targetRes.Resolved); err != nil {
		fmt.Fprintf(stderr, "photree: %s\n", err.Error())
		return 2
	}

	// 実行前確認 (FR-036/037)。dry-run は FS を一切変更しないので skip。
	if !cfg.DryRun {
		req := cli.ConfirmRunRequest{ResolvedSrc: resolvedSrc, Target: targetRes}
		proceed, code := runConfirmation(cfg, stdin, stdout, stderr, req)
		if code != 0 {
			return code
		}
		if !proceed {
			fmt.Fprintln(stdout, "Aborted.")
			return 0
		}
		if !targetRes.Exists {
			if err := os.MkdirAll(targetRes.Resolved, 0755); err != nil {
				fmt.Fprintf(stderr, "photree: failed to create target %s: %s\n", targetRes.Resolved, err.Error())
				return 1
			}
		}
	}

	// SIGINT handling (FR-034)
	ctx, stop := importer.SetupSignalHandler(context.Background())
	defer stop()

	if cfg.DryRun {
		out.Printf("[dry-run] Run import\n")
	} else {
		out.Printf("Run import\n")
	}
	out.Printf("%s ==> %s\n\n", resolvedSrc, targetRes.Resolved)

	runCfg := importer.RunConfig{
		Source:    resolvedSrc,
		Target:    targetRes.Resolved,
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

// runConfirmation は FR-036/037 の確認プロンプトを表示し、ユーザー判定を返す。
// 戻り値: (proceed, exitCode)。exitCode が 0 以外なら即座に return すること。
func runConfirmation(cfg *cli.Config, stdin io.Reader, stdout, stderr io.Writer, req cli.ConfirmRunRequest) (bool, int) {
	if cfg.Yes {
		return true, 0
	}
	if !cli.IsTerminal(stdin) {
		fmt.Fprintf(stderr, "photree: %s\n", cli.ErrNonInteractive.Error())
		return false, 2
	}
	for _, line := range cli.RenderConfirmBlock(req) {
		fmt.Fprintln(stdout, line)
	}
	fmt.Fprint(stdout, cli.PromptText(req.Target))
	proceed, err := cli.Confirm(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "photree: %s\n", err.Error())
		return false, 2
	}
	return proceed, 0
}
