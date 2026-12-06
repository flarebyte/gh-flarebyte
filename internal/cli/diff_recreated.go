// purpose: Compare baseline content with paths recreated after an index deletion.
package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Git omits untracked content for an index-deleted path. Compare its two byte
// snapshots outside the repository instead; never stage it or write Git objects.
func (g diffGit) collectRecreated(file diffFile, detail diffDetail, path string, old, data []byte, context int, hash *[32]byte) (diffFile, diffDetail, *[32]byte, error) {
	attrs, err := g.run("check-attr", "-z", "diff", "--", path)
	if err != nil {
		return file, detail, nil, err
	}
	fields := bytes.Split(attrs, []byte{0})
	file.Binary = !utf8.Valid(old) || !utf8.Valid(data) || bytes.ContainsRune(old, 0) || bytes.ContainsRune(data, 0) || (len(fields) > 2 && string(fields[2]) == "unset")
	if bytes.Equal(old, data) && file.OldMode != nil && file.NewMode != nil && *file.OldMode == *file.NewMode {
		detail.Content = diffContent{Kind: "unified-diff", Text: diffString("")}
		return file, detail, hash, nil
	}
	if file.Binary {
		a, b := int64(len(old)), int64(len(data))
		detail.Content = diffContent{Kind: "binary", OldBytes: &a, NewBytes: &b}
		return file, detail, hash, nil
	}
	dir, err := os.MkdirTemp("", "gh-flarebyte-diff-")
	if err != nil {
		return file, detail, nil, err
	}
	defer os.RemoveAll(dir)
	oldPath, newPath := filepath.Join(dir, "old"), filepath.Join(dir, "new")
	if err = os.WriteFile(oldPath, old, 0o600); err != nil {
		return file, detail, nil, err
	}
	if err = os.WriteFile(newPath, data, 0o600); err != nil {
		return file, detail, nil, err
	}
	// --no-index returns 1 when differences exist. Capture that successful result.
	cmd := exec.CommandContext(g.ctx, "git", "--no-pager", "diff", "--no-index", "--no-ext-diff", "--no-textconv", "--no-color", "--diff-algorithm=myers", "--no-indent-heuristic", "--inter-hunk-context=0", "--unified="+strconv.Itoa(context), "--", oldPath, newPath)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_OPTIONAL_LOCKS=0")
	patch, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return file, detail, nil, fmt.Errorf("compare recreated %q: %w", path, err)
		}
	}
	start := bytes.Index(patch, []byte("@@"))
	a, d := 0, 0
	body := []byte{}
	if start >= 0 {
		body = patch[start:]
		for _, line := range bytes.Split(body, []byte{'\n'}) {
			if len(line) > 0 {
				if line[0] == '+' {
					a++
				}
				if line[0] == '-' {
					d++
				}
			}
		}
	}
	file.Additions = &a
	file.Deletions = &d
	var header strings.Builder
	fmt.Fprintf(&header, "diff --git %s %s\n", strconv.Quote("a/"+path), strconv.Quote("b/"+path))
	kind := "unified-diff"
	if file.OldMode != nil && file.NewMode != nil && *file.OldMode != *file.NewMode {
		fmt.Fprintf(&header, "old mode %s\nnew mode %s\n", *file.OldMode, *file.NewMode)
		if start < 0 {
			kind = "mode-change"
		}
	}
	if start >= 0 {
		fmt.Fprintf(&header, "--- %s\n+++ %s\n", strconv.Quote("a/"+path), strconv.Quote("b/"+path))
	}
	detail.Content = diffContent{Kind: kind, Text: diffString(header.String() + string(body)), OldMode: file.OldMode, NewMode: file.NewMode}
	return file, detail, hash, nil
}
