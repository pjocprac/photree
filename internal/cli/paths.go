package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveAndValidate は source と target の生引数を解釈し、絶対・正準なパスへ解決して返す。
//
// FR-001:
//   - 相対パスは CWD 基準で絶対化
//   - パス中のシンボリックリンクを EvalSymlinks で正準化
//   - どちらも実在するディレクトリであること
//   - source == target は拒否
//   - source が target の子孫 (source ⊂ target) は拒否
//
// 逆方向 (target ⊂ source) はここでは拒否しない。再帰モードの走査除外 (FR-033(d)) で扱う。
func ResolveAndValidate(sourceArg, targetArg string) (resolvedSrc, resolvedDst string, err error) {
	resolvedSrc, err = resolveDir(sourceArg, "source")
	if err != nil {
		return "", "", err
	}
	resolvedDst, err = resolveDir(targetArg, "target")
	if err != nil {
		return "", "", err
	}

	if resolvedSrc == resolvedDst {
		return "", "", fmt.Errorf("source and target must not be the same path: %s", resolvedSrc)
	}

	if isDescendant(resolvedSrc, resolvedDst) {
		return "", "", fmt.Errorf("source must not be inside target: source=%s target=%s", resolvedSrc, resolvedDst)
	}

	return resolvedSrc, resolvedDst, nil
}

func resolveDir(arg, label string) (string, error) {
	if arg == "" {
		return "", fmt.Errorf("%s path must not be empty", label)
	}
	abs, err := filepath.Abs(arg)
	if err != nil {
		return "", fmt.Errorf("%s abs: %w", label, err)
	}
	canonical, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", label, arg, err)
	}
	st, err := os.Stat(canonical)
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", label, arg, err)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("%s %s: not a directory", label, arg)
	}
	return canonical, nil
}

// isDescendant は child が parent の真下にあるかを返す (parent == child の場合は false)。
func isDescendant(child, parent string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	if rel == "." || rel == "" {
		return false
	}
	// ".." で始まるなら child は parent の外。
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}
