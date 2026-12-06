// purpose: Inspect submodule changes and disable filters in initialized submodules.
package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func (g diffGit) collectSubmodule(c diffChange, file diffFile, detail diffDetail, data []byte, hash *[32]byte) (diffFile, diffDetail, *[32]byte, error) {
	detail.Content = diffContent{Kind: "submodule", OldMode: file.OldMode, NewMode: file.NewMode}
	if c.oldMode == "160000" {
		detail.Content.OldCommit = diffString(c.oldID)
	}
	if c.newMode == "160000" {
		detail.Content.NewCommit = diffString(c.newID)
		entry, e := g.run("ls-files", "--stage", "-z", "--", c.path)
		if e != nil {
			return file, detail, nil, e
		}
		fields := strings.Fields(string(bytes.SplitN(entry, []byte{'\t'}, 2)[0]))
		if len(fields) >= 2 && fields[0] == "160000" {
			detail.Content.NewCommit = &fields[1]
		}
		sub := diffGit{ctx: g.ctx, root: filepath.Join(g.root, c.path), config: g.config}
		// An uninitialized submodule can otherwise resolve its parent's HEAD.
		if info, e := os.Lstat(sub.root); e == nil && info.IsDir() {
			top, e := sub.text("rev-parse", "--show-toplevel")
			if e == nil && filepath.Clean(top) == filepath.Clean(sub.root) {
				if e = sub.disableFilters(); e != nil {
					return file, detail, nil, e
				}
				if commit, e := sub.text("rev-parse", "--verify", "HEAD"); e == nil {
					detail.Content.NewCommit = &commit
				}
				state, e := sub.state()
				if e != nil {
					return file, detail, nil, e
				}
				detail.Content.Dirty = len(state) > 0
			}
		}
	} else if c.status != "deleted" {
		if utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
			detail.Content.Text = diffString(string(data))
		} else {
			file.Binary = true
			size := int64(len(data))
			detail.Content.NewBytes = &size
		}
	}
	return file, detail, hash, nil
}

// Parent Git status/diff can inspect initialized submodules. Disable their
// configured filters before that happens, including filters in nested modules.
func (g *diffGit) disableSubmoduleFilters() error {
	entries, err := g.run("ls-files", "--stage", "-z")
	if err != nil {
		return err
	}
	for _, entry := range bytes.Split(entries, []byte{0}) {
		header, name, ok := bytes.Cut(entry, []byte{'\t'})
		if !ok || !bytes.HasPrefix(header, []byte("160000 ")) {
			continue
		}
		full := g.root
		safe := true
		for _, part := range strings.Split(string(name), "/") {
			full = filepath.Join(full, part)
			info, e := os.Lstat(full)
			if e != nil || !info.IsDir() {
				safe = false
				break
			}
		}
		if !safe {
			continue
		}
		sub := diffGit{ctx: g.ctx, root: full}
		top, e := sub.text("rev-parse", "--show-toplevel")
		if e != nil || filepath.Clean(top) != filepath.Clean(full) {
			continue
		}
		if e = sub.disableFilters(); e != nil {
			return e
		}
		if e = sub.disableSubmoduleFilters(); e != nil {
			return e
		}
		g.config = append(g.config, sub.config...)
	}
	return nil
}
