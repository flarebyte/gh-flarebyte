// purpose: Execute Bun/Python scripts and e2e suites independently of the build language.
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/flarebyte/gh-flarebyte/internal/config"
	"github.com/spf13/cobra"
)

// Working directories belong to each child process; never change the parent cwd.
var runToolingCapture = func(name string, args, env []string, dir string) (string, string, error) {
	cmd, err := newAllowedDevCommand(name, args)
	if err != nil {
		return "", "", err
	}
	cmd.Dir, cmd.Env = dir, env
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	return stdout.String(), stderr.String(), err
}

func newToolingCommand(kind string, stdout, stderr io.Writer) *cobra.Command {
	cmd := &cobra.Command{Use: kind, Short: "Run configured " + kind + " using Bun or Python 3", Args: noExtraArgs}
	if kind == "script" {
		cmd.Use = "script <file> -- [args...]"
		cmd.Args = cobra.MinimumNArgs(1)
	}
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		return resultToError(runTooling(kind, args, stdout, stderr))
	}
	return cmd
}

func containedPath(root, path string) (string, error) {
	if filepath.IsAbs(path) {
		return "", fmt.Errorf("path must be relative: %s", path)
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	base, err = filepath.Abs(base)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(base, path))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(base, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes configured root: %s", path)
	}
	return resolved, nil
}

func regularToolingFile(root, name string) error {
	path, err := containedPath(root, name)
	if err != nil {
		return fmt.Errorf("requires %s: %w", name, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("requires regular file %s", name)
	}
	return nil
}

func prepareTooling(repo string, cfg *config.ToolingConfig, env []string) (string, error) {
	if cfg.Dependencies == nil {
		return "", nil
	}
	deps := cfg.Dependencies
	root, err := containedPath(repo, deps.Root)
	if err != nil {
		return "", err
	}
	var files, args []string
	switch deps.Manager {
	case "bun":
		files = []string{"package.json", "bun.lock"}
		args = []string{"install", "--frozen-lockfile", "--ignore-scripts"}
	case "npm":
		files = []string{"package.json", "package-lock.json"}
		args = []string{"ci", "--ignore-scripts", "--no-audit", "--no-fund"}
	case "uv":
		files = []string{"pyproject.toml", "uv.lock"}
		args = []string{"sync", "--locked"}
	}
	for _, name := range files {
		if err := regularToolingFile(root, name); err != nil {
			return "", err
		}
	}
	out, diagnostics, err := runToolingCapture(deps.Manager, args, env, root)
	if err != nil {
		return "", fmt.Errorf("%s dependency preparation failed: %w\n%s", deps.Manager, err, strings.TrimSpace(out+"\n"+diagnostics))
	}
	return root, nil
}

func runTooling(kind string, args []string, stdout, stderr io.Writer) Result {
	start := time.Now()
	cfg, usage := loadConfigOrUsage(stderr)
	fail := func(code int, err error) Result {
		_, _ = fmt.Fprintln(stderr, err)
		result := Result{ExitCode: code, Err: err}
		if kind == "e2e" {
			printDevResult(stdout, stderr, cfg, "test", start, result)
		}
		return result
	}
	if usage != nil {
		if kind == "e2e" {
			printDevResult(stdout, stderr, cfg, "test", start, *usage)
		}
		return *usage
	}
	suite := cfg.E2E
	if kind == "script" {
		suite = cfg.Script
	}
	if suite == nil {
		return fail(ExitUsage, fmt.Errorf("configure the optional %s section in .gh-flarebyte.cue first", kind))
	}
	repo, err := os.Getwd()
	if err != nil {
		return fail(ExitFailure, err)
	}
	root, err := containedPath(repo, suite.Root)
	if err != nil {
		return fail(ExitUsage, err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return fail(ExitUsage, fmt.Errorf("%s.root must be an existing directory", kind))
	}
	var entry string
	if kind == "script" {
		entry, err = containedPath(root, args[0])
		if err != nil {
			return fail(ExitUsage, err)
		}
		ext := filepath.Ext(entry)
		if (suite.Runtime == "bun" && ext != ".ts" && ext != ".mts" && ext != ".cts" && ext != ".tsx") || (suite.Runtime == "python3" && ext != ".py") {
			return fail(ExitUsage, fmt.Errorf("script extension does not match runtime %s", suite.Runtime))
		}
		if err := regularToolingFile(root, args[0]); err != nil {
			return fail(ExitUsage, err)
		}
	}
	env := buildCommandEnv(cfg, stderr)
	depRoot, err := prepareTooling(repo, suite, env)
	if err != nil {
		return fail(ExitFailure, err)
	}
	if kind == "e2e" {
		return runE2E(cfg, suite.Runtime, repo, root, depRoot, env, stdout, stderr, start)
	}

	command := append([]string{entry}, args[1:]...)
	if suite.Runtime == "bun" {
		command = append([]string{"--no-install", "run"}, command...)
	}
	out, diagnostics, err := executeTooling(suite.Runtime, depRoot, repo, command, env)
	_, _ = io.WriteString(stdout, out)
	_, _ = io.WriteString(stderr, diagnostics)
	if err != nil {
		return fail(toolingExitCode(err), fmt.Errorf("script failed: %w", err))
	}
	return Result{ExitCode: ExitOK}
}

func executeTooling(runtime, depRoot, repo string, args, env []string) (string, string, error) {
	if runtime == "python3" && depRoot != "" {
		args = append([]string{"run", "--project", depRoot, "--no-sync", "python3"}, args...)
		runtime = "uv"
	}
	return runToolingCapture(runtime, args, env, repo)
}

func toolingExitCode(err error) int {
	if status, ok := err.(interface{ ExitCode() int }); ok && status.ExitCode() > 0 {
		return status.ExitCode()
	}
	return ExitFailure
}
