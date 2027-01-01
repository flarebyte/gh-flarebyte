// purpose: Compare the checkout's release version with committed main and display the latest GitHub release.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/flarebyte/gh-flarebyte/internal/config"
	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"
)

func newVersionCobraCommand(stdout, stderr io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Compare the configured release version with main and show the latest GitHub release",
		Args:  noExtraArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return resultToError(runVersion(cmd.Context(), stdout, stderr))
		},
	}
	cmd.AddCommand(newVersionGenerateCommand(stdout, stderr))
	return cmd
}

func runVersion(ctx context.Context, stdout, stderr io.Writer) Result {
	start := time.Now()
	cfg := config.Config{}
	current, mainVersion, latest := "unavailable", "unavailable", "unavailable"
	finish := func(code int, err error) Result {
		// The status line is also the version report, so always show it.
		cfg.DevOutput.ShowPassed = true
		summary := devSummary{Kind: "version", Status: "PASS", Duration: time.Since(start),
			Details: fmt.Sprintf("current=%s main=%s latest=%q", current, mainVersion, latest)}
		if err != nil {
			summary.Status = "FAIL"
			summary.Details += fmt.Sprintf(" | %s", strings.ReplaceAll(err.Error(), "\n", " "))
			printDevSummary(stderr, cfg, summary)
		} else {
			printDevSummary(stdout, cfg, summary)
		}
		return Result{ExitCode: code, Err: err}
	}

	git := diffGit{ctx: ctx, root: "."}
	root, err := git.run("rev-parse", "--show-toplevel")
	if err != nil {
		return finish(ExitFailure, fmt.Errorf("run inside the repository working tree: %w", err))
	}
	git.root = strings.TrimSuffix(string(root), "\n")
	cfg, err = config.Load(filepath.Join(git.root, config.DefaultPath))
	if err != nil {
		return finish(ExitUsage, err)
	}
	currentVersion, err := resolveReleaseVersion(cfg.Release, func(source string) (string, error) {
		if !filepath.IsAbs(source) {
			source = filepath.Join(git.root, source)
		}
		return resolveVersionFromSource(source)
	})
	if err != nil {
		return finish(ExitFailure, fmt.Errorf("current release version: %w", err))
	}
	current = currentVersion
	latest = latestReleaseTag(ctx, cfg.Project.Org+"/"+cfg.Project.Repo)
	if mainVersion, err = readMainVersion(git); err != nil {
		mainVersion = "unavailable"
		if !errors.Is(err, errMissingMainVersionSource) {
			return finish(ExitFailure, err)
		}
		return finish(ExitOK, nil)
	}
	branch, err := git.text("symbolic-ref", "--quiet", "HEAD")
	var status *exec.ExitError
	if err != nil && (!errors.As(err, &status) || status.ExitCode() != 1) {
		return finish(ExitFailure, err)
	}
	if branch != "refs/heads/main" && current == mainVersion {
		source := cfg.Release.VersionSource
		if source == "" {
			source = "release.version in " + config.DefaultPath
		}
		return finish(ExitFailure, fmt.Errorf("increment the version in %q before releasing", source))
	}
	return finish(ExitOK, nil)
}

func latestReleaseTag(ctx context.Context, repo string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "release", "view", "--repo", repo, "--json", "tagName")
	data, err := cmd.Output()
	if err != nil {
		return "unavailable"
	}
	var release struct {
		TagName string `json:"tagName"`
	}
	if err := json.Unmarshal(data, &release); err != nil || release.TagName == "" {
		return "unavailable"
	}
	return release.TagName
}

var errMissingMainVersionSource = errors.New("version source is missing from main")

func readMainVersion(git diffGit) (string, error) {
	commit, err := git.text("rev-parse", "--verify", "refs/heads/main^{commit}")
	if err != nil {
		commit, err = git.text("rev-parse", "--verify", "refs/remotes/origin/main^{commit}")
		if err != nil {
			return "", fmt.Errorf("main is unavailable. Fetch origin/main or create a local main branch")
		}
	}
	read := func(source string) ([]byte, error) {
		if !filepath.IsAbs(source) {
			source = filepath.Join(git.root, source)
		}
		rel, err := filepath.Rel(git.root, source)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("main version source %q is outside the repository", source)
		}
		path := filepath.ToSlash(rel)
		data, err := git.run("cat-file", "blob", commit+":"+path)
		if err != nil {
			entry, treeErr := git.run("--literal-pathspecs", "ls-tree", "--full-tree", commit, "--", path)
			if treeErr == nil && len(entry) == 0 {
				return nil, fmt.Errorf("%w: %q", errMissingMainVersionSource, source)
			}
		}
		return data, err
	}
	data, err := read(config.DefaultPath)
	if err != nil {
		if errors.Is(err, errMissingMainVersionSource) {
			return "", fmt.Errorf("main is missing %s", config.DefaultPath)
		}
		return "", fmt.Errorf("read main's %s: %w", config.DefaultPath, err)
	}
	cfg, err := config.Parse(data)
	if err != nil {
		return "", fmt.Errorf("parse main's %s: %w", config.DefaultPath, err)
	}
	version, err := resolveReleaseVersion(cfg.Release, func(source string) (string, error) {
		data, err := read(source)
		if err != nil {
			return "", err
		}
		if filepath.Base(source) == "Cargo.toml" {
			return readCommittedCargoVersion(source, data, read)
		}
		return parseVersionSource(source, data)
	})
	if err != nil {
		return "", fmt.Errorf("main release version: %w", err)
	}
	return version, nil
}

func readCommittedCargoVersion(source string, data []byte, read func(string) ([]byte, error)) (string, error) {
	type cargoWorkspace struct {
		Package struct {
			Version string `toml:"version"`
		} `toml:"package"`
	}
	var manifest struct {
		Package struct {
			Version   any    `toml:"version"`
			Workspace string `toml:"workspace"`
		} `toml:"package"`
		Workspace *cargoWorkspace `toml:"workspace"`
	}
	if err := toml.Unmarshal(data, &manifest); err != nil {
		return "", fmt.Errorf("parse %s: %w", source, err)
	}
	if version, ok := manifest.Package.Version.(string); ok && config.IsSemver(version) {
		return version, nil
	}
	inherited, _ := manifest.Package.Version.(map[string]any)
	if inherited["workspace"] != true {
		return "", fmt.Errorf("%s must specify a semantic package version", source)
	}
	workspace := manifest.Workspace
	if explicit := manifest.Package.Workspace; explicit != "" {
		dir := explicit
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(filepath.Dir(source), dir)
		}
		data, err := read(filepath.Join(dir, "Cargo.toml"))
		if err != nil {
			return "", err
		}
		manifest.Workspace = nil
		if err := toml.Unmarshal(data, &manifest); err != nil {
			return "", err
		}
		workspace = manifest.Workspace
	} else {
		for dir := filepath.Dir(source); workspace == nil; {
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
			data, err := read(filepath.Join(dir, "Cargo.toml"))
			if err != nil {
				continue
			}
			if err := toml.Unmarshal(data, &manifest); err != nil {
				return "", err
			}
			workspace = manifest.Workspace
		}
	}
	if workspace == nil || !config.IsSemver(workspace.Package.Version) {
		return "", fmt.Errorf("%s must inherit a semantic workspace package version", source)
	}
	return workspace.Package.Version, nil
}
