package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Test_US4_DryRunBitIdentical verifies SC-006:
// --dry-run leaves source/target directory trees bit-for-bit unchanged.
func Test_US4_DryRunBitIdentical(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	// source にファイルを配置 (うち 1 つは target の既存と同内容になるよう後で調整)
	contentA := buildJPEGWithEXIF(t, "2025:03:14 12:00:00")
	contentB := buildJPEGWithEXIF(t, "2025:06:01 18:30:00")
	writeFile(t, filepath.Join(src, "A.jpg"), contentA)
	writeFile(t, filepath.Join(src, "B.jpg"), contentB)

	// target に既存: A と同内容 (dry-run で duplicate 判定されるはず、削除してはいけない)
	existingDir := filepath.Join(dst, "2025", "2025-03-14")
	if err := os.MkdirAll(existingDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(existingDir, "A.jpg"), contentA)

	srcBefore := snapshotTree(t, src)
	dstBefore := snapshotTree(t, dst)

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "-n", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}

	srcAfter := snapshotTree(t, src)
	dstAfter := snapshotTree(t, dst)
	if !mapsEqual(srcBefore, srcAfter) {
		t.Errorf("source changed: before=%v after=%v", srcBefore, srcAfter)
	}
	if !mapsEqual(dstBefore, dstAfter) {
		t.Errorf("target changed: before=%v after=%v", dstBefore, dstAfter)
	}

	out := stdout.String()
	// A は duplicate 判定されて SKIP 行になる
	if !strings.Contains(out, "A.jpg") || !strings.Contains(out, "SKIP (duplicate of existing)") {
		t.Errorf("expected SKIP for A.jpg: %q", out)
	}
	// B は通常移動予定
	if !strings.Contains(out, "B.jpg -> 2025/2025-06-01/B.jpg") {
		t.Errorf("expected B.jpg dry-run move line: %q", out)
	}
	// サマリは "would be imported" 形式
	if !strings.Contains(out, "would be imported") || !strings.Contains(out, "would be skipped as duplicates") {
		t.Errorf("expected dry-run summary form: %q", out)
	}
	// per-file 行とサマリは全て [dry-run] prefix を持つ
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		// ヘッダ行は [dry-run] Run import / 絶対パス行 (==>) を許容
		if strings.HasPrefix(line, "[dry-run]") {
			continue
		}
		if strings.Contains(line, " ==> ") && (strings.HasPrefix(line, "/") || strings.HasPrefix(line, src)) {
			continue
		}
		t.Errorf("line missing [dry-run] prefix: %q", line)
	}
}

// Test_US4_DryRunShowsRenameLabel: 同名別内容 → "(renamed: collision)" を予告
func Test_US4_DryRunShowsRenameLabel(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	existing := buildJPEGWithEXIF(t, "2025:03:14 12:00:00")
	incoming := append([]byte{}, existing...)
	incoming = append(incoming, []byte("trailer")...)

	targetDir := filepath.Join(dst, "2025", "2025-03-14")
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(targetDir, "X.jpg"), existing)
	writeFile(t, filepath.Join(src, "X.jpg"), incoming)

	var stdout, stderr bytes.Buffer
	if exit := run("photree", []string{"-y", "-n", src, dst}, nil, &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "X.jpg -> 2025/2025-03-14/X-2.jpg") {
		t.Errorf("expected X-2.jpg dry-run: %q", out)
	}
	if !strings.Contains(out, "(renamed: collision)") {
		t.Errorf("expected (renamed: collision) label: %q", out)
	}
}

// snapshotTree returns path->hash for all files under root.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		h := sha256.Sum256(data)
		out[rel] = hex.EncodeToString(h[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	keys := make([]string, 0, len(a))
	for k := range a {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if a[k] != b[k] {
			return false
		}
	}
	return true
}
