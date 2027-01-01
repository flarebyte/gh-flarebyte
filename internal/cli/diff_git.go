// purpose: Run read-only Git commands and disable repository-configured filters.
package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

type diffGit struct {
	ctx    context.Context
	root   string
	config []string
}

func (g diffGit) run(args ...string) ([]byte, error) {
	name := args[0]
	global := []string{"--no-pager", "-c", "core.quotePath=true", "-c", "core.fsmonitor=false", "-c", "diff.suppressBlankEmpty=false"}
	// check-ignore accepts pathnames and rejects literal pathspec magic.
	if name != "check-ignore" {
		global = append(global, "--literal-pathspecs")
	}
	args = append(append(global, g.config...), args...)
	cmd := exec.CommandContext(g.ctx, "git", args...)
	cmd.Dir = g.root
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w (%s)", name, err, strconv.Quote(strings.TrimSpace(diagnostic.String())))
	}
	return out.Bytes(), nil
}
func (g diffGit) text(args ...string) (string, error) {
	b, err := g.run(args...)
	return strings.TrimSpace(string(b)), err
}
func diffArgs() []string {
	return []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames", "--ignore-submodules=none", "--submodule=short", "--full-index", "--output-indicator-new=+", "--output-indicator-old=-", "--output-indicator-context= ", "--src-prefix=a/", "--dst-prefix=b/", "--diff-algorithm=myers", "--no-indent-heuristic", "--inter-hunk-context=0"}
}
func (g diffGit) state() ([]byte, error) {
	return g.run("status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=none")
}

// Disable attribute-selected clean/process filters as well as diff/textconv
// drivers. The report reads repository data without running repository hooks.
func (g *diffGit) disableFilters() error {
	names, err := g.run("config", "--null", "--name-only", "--get-regexp", `^filter\..*\.(clean|smudge|process|required)$`)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return nil
		}
		return err
	}
	for _, name := range bytes.Split(names, []byte{0}) {
		if len(name) == 0 {
			continue
		}
		value := ""
		if bytes.HasSuffix(name, []byte(".required")) {
			value = "false"
		}
		g.config = append(g.config, "-c", string(name)+"="+value)
	}
	return nil
}
