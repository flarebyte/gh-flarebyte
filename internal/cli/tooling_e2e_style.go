// purpose: Lint and format the configured E2E suite using its runtime's tool.
package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/flarebyte/gh-flarebyte/internal/config"
)

func runE2EStyle(cfg *config.ToolingConfig, kind string, env []string) error {
	if cfg == nil {
		return nil
	}
	repo, err := os.Getwd()
	if err != nil {
		return err
	}
	root, err := containedPath(repo, cfg.Root)
	if err != nil {
		return fmt.Errorf("resolve e2e.root: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("e2e.root must be an existing directory")
	}

	tool, docs := "ruff", "https://docs.astral.sh/ruff/installation/"
	localPaths := []string{filepath.Join(".venv", "bin", "ruff"), filepath.Join(".venv", "Scripts", "ruff.exe")}
	args := []string{"check", "."}
	if kind == "format" {
		args = []string{"format", "."}
	}
	if cfg.Runtime == "bun" {
		tool, docs = "biome", "https://biomejs.dev/installation/install-biome/"
		localPaths = []string{filepath.Join("node_modules", ".bin", "biome")}
		args = []string{"lint", "."}
		if kind == "format" {
			args = []string{"format", "--write", "."}
		}
	}

	binary, err := findE2EStyleTool(tool, root, repo, localPaths)
	if err != nil {
		return fmt.Errorf("e2e.runtime %q requires %s for %s. On macOS, run brew install %s\n%s", cfg.Runtime, tool, kind, tool, docs)
	}
	cmd := exec.Command(binary, args...)
	cmd.Dir, cmd.Env = root, env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("e2e %s with %s failed: %w", kind, tool, commandError(err, string(out)))
	}
	return nil
}

func findE2EStyleTool(tool, root, repo string, localPaths []string) (string, error) {
	for _, dir := range []string{root, repo} {
		for _, rel := range localPaths {
			if path, err := exec.LookPath(filepath.Join(dir, rel)); err == nil {
				return path, nil
			}
		}
	}
	return exec.LookPath(tool)
}
