// purpose: Read working-tree content and verify that the captured snapshot is still current.
package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Read symlink targets without following them. Reject symlink ancestors and
// special files. Intentionally absent sparse paths use their index blob.
func (g diffGit) readTarget(path string) ([]byte, string, error) {
	parts := strings.Split(filepath.FromSlash(path), string(filepath.Separator))
	prefix := g.root
	for _, part := range parts[:len(parts)-1] {
		prefix = filepath.Join(prefix, part)
		if info, e := os.Lstat(prefix); e == nil && info.Mode()&os.ModeSymlink != 0 {
			return nil, "", fmt.Errorf("refusing symlink ancestor for %q", path)
		}
	}
	full := filepath.Join(g.root, filepath.FromSlash(path))
	info, err := os.Lstat(full)
	if os.IsNotExist(err) {
		entry, e := g.run("ls-files", "-t", "--", path)
		if e == nil && bytes.HasPrefix(entry, []byte("S ")) {
			b, e := g.run("cat-file", "blob", ":"+path)
			return b, "100644", e
		}
	}
	if err != nil {
		return nil, "", fmt.Errorf("read %q: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, e := os.Readlink(full)
		return []byte(target), "120000", e
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("unsupported nonregular file %q", path)
	}
	mode := "100644"
	if info.Mode()&0o111 != 0 {
		mode = "100755"
	}
	b, err := os.ReadFile(full)
	return b, mode, err
}

func (g diffGit) verifySnapshot(before []byte, head string, fingerprints map[string][32]byte) error {
	after, err := g.state()
	if err != nil {
		return err
	}
	currentHead, err := g.text("rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	if !bytes.Equal(before, after) || currentHead != head {
		return fmt.Errorf("repository changed during collection; rerun diff")
	}
	for path, want := range fingerprints {
		b, _, e := g.readTarget(path)
		if e != nil || sha256.Sum256(b) != want {
			return fmt.Errorf("file %q changed during collection; rerun diff", path)
		}
	}
	return nil
}
