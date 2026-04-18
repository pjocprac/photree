package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// TargetResolution は target 引数の解決結果。
// Exists が true なら Resolved は canonical な既存ディレクトリ。
// false なら Resolved は既存祖先 (ExistingAncestor) + 未存在部分を連結した
// 論理的な絶対パス (FR-037 の確認表示と MkdirAll に使う)。
type TargetResolution struct {
	Raw              string // 引数の生の文字列
	Resolved         string // 最終的な絶対パス (未存在部分を含む場合あり)
	Exists           bool
	ExistingAncestor string // 最も近い実在ディレクトリ (canonical)
}

// ResolveSource は FR-001 に従い source 引数を絶対・正準な実在ディレクトリに解決する。
// 実在しない / ディレクトリでない / 空文字列ならエラー。
func ResolveSource(arg string) (string, error) {
	return resolveExistingDir(arg, "source")
}

// ResolveTarget は target 引数を解決する。未存在でも (祖先が辿れる限り) エラーにしない。
func ResolveTarget(arg string) (*TargetResolution, error) {
	if arg == "" {
		return nil, errors.New("target path must not be empty")
	}
	abs, err := filepath.Abs(arg)
	if err != nil {
		return nil, fmt.Errorf("target abs: %w", err)
	}

	info, statErr := os.Stat(abs)
	if statErr == nil {
		if !info.IsDir() {
			return nil, fmt.Errorf("target %s: not a directory", arg)
		}
		canonical, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, fmt.Errorf("target %s: %w", arg, err)
		}
		return &TargetResolution{
			Raw:              arg,
			Resolved:         canonical,
			Exists:           true,
			ExistingAncestor: canonical,
		}, nil
	}
	if !errors.Is(statErr, os.ErrNotExist) {
		return nil, fmt.Errorf("target %s: %w", arg, statErr)
	}

	// 未存在: 最も近い既存祖先を探す
	ancestor, remainder := findExistingAncestor(abs)
	if ancestor == "" {
		return nil, fmt.Errorf("target %s: no existing ancestor found", arg)
	}
	canonicalAncestor, err := filepath.EvalSymlinks(ancestor)
	if err != nil {
		return nil, fmt.Errorf("target %s: %w", arg, err)
	}
	resolved := canonicalAncestor
	if remainder != "" {
		resolved = filepath.Join(canonicalAncestor, remainder)
	}
	return &TargetResolution{
		Raw:              arg,
		Resolved:         resolved,
		Exists:           false,
		ExistingAncestor: canonicalAncestor,
	}, nil
}

// ValidateRelation は FR-001 の (i) source == target、(ii) source ⊂ target を拒否する。
// target が target 自身よりも深い source を内包する関係 (target ⊂ source) は
// 再帰モード時の FR-033(d) で処理するのでここでは通す。
func ValidateRelation(resolvedSrc, resolvedDst string) error {
	if resolvedSrc == resolvedDst {
		return fmt.Errorf("source and target must not be the same path: %s", resolvedSrc)
	}
	if isDescendant(resolvedSrc, resolvedDst) {
		return fmt.Errorf("source must not be inside target: source=%s target=%s", resolvedSrc, resolvedDst)
	}
	return nil
}

// ResolveAndValidate はユーティリティで、従来の 1 段階検証を維持する。
// 未存在 target を認めず、両方とも実在を要求する既存呼び出し (e.g. テスト) のために残す。
func ResolveAndValidate(sourceArg, targetArg string) (resolvedSrc, resolvedDst string, err error) {
	resolvedSrc, err = ResolveSource(sourceArg)
	if err != nil {
		return "", "", err
	}
	resolvedDst, err = resolveExistingDir(targetArg, "target")
	if err != nil {
		return "", "", err
	}
	if err := ValidateRelation(resolvedSrc, resolvedDst); err != nil {
		return "", "", err
	}
	return resolvedSrc, resolvedDst, nil
}

// resolveExistingDir は実在ディレクトリに解決する。source / 旧 target 用。
func resolveExistingDir(arg, label string) (string, error) {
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

// findExistingAncestor は abs を親方向に遡り、最初に実在するディレクトリを返す。
// remainder は ancestor から abs までの相対パス (例: "2025/new-import")。
// 一つも実在する祖先が無ければ existing == ""。
func findExistingAncestor(abs string) (existing, remainder string) {
	// 親方向に上がりながら base 名を集める。
	var parts []string
	current := abs
	for {
		info, err := os.Stat(current)
		if err == nil && info.IsDir() {
			return current, joinRev(parts)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", ""
		}
		parts = append(parts, filepath.Base(current))
		current = parent
	}
}

// joinRev は収集順 (末尾→先頭) の部分名を filepath.Join 順に並べ替えて結合する。
func joinRev(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	reversed := make([]string, len(parts))
	for i, p := range parts {
		reversed[len(parts)-1-i] = p
	}
	return filepath.Join(reversed...)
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
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}
