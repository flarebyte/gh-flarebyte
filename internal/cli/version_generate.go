// purpose: Resolve source identity and generate build metadata without compiling.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/flarebyte/gh-flarebyte/internal/buildmetadata"
	"github.com/flarebyte/gh-flarebyte/internal/config"
	"github.com/spf13/cobra"
)

const metadataDateLayout = "2006-01-02T15:04:05Z"
const defaultGoMetadataPath = "internal/buildinfo/build_info_generated.go"

var fullCommitID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

type versionGenerateOptions struct {
	commit, date, target string
	githubActions        bool
}

func newVersionGenerateCommand(stdout, stderr io.Writer) *cobra.Command {
	var opts versionGenerateOptions
	cmd := &cobra.Command{
		Use: "generate", Short: "Generate build metadata source for a Go executable", Args: noExtraArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fail := func(code int, err error) error {
				fmt.Fprintln(stderr, err)
				return exitCodeError{code: code, err: err}
			}
			if cmd.Flags().Changed("commit") == opts.githubActions {
				return fail(ExitUsage, fmt.Errorf("specify exactly one of --commit or --github-actions"))
			}
			if opts.githubActions {
				if os.Getenv("GITHUB_ACTIONS") != "true" {
					return fail(ExitUsage, fmt.Errorf("--github-actions requires a GitHub Actions checkout"))
				}
				opts.commit = os.Getenv("GITHUB_SHA")
			}
			if !fullCommitID.MatchString(opts.commit) {
				return fail(ExitUsage, fmt.Errorf("a full lowercase Git commit ID is required"))
			}
			if cmd.Flags().Changed("date") {
				date, err := time.Parse(metadataDateLayout, opts.date)
				if err != nil || date.Format(metadataDateLayout) != opts.date {
					return fail(ExitUsage, fmt.Errorf("--date requires a UTC timestamp in YYYY-MM-DDTHH:MM:SSZ format"))
				}
			}
			configPath, err := config.ResolvePath("")
			if err != nil {
				return fail(ExitFailure, err)
			}
			info, err := os.Lstat(configPath)
			if err != nil {
				return fail(ExitUsage, err)
			}
			if !info.Mode().IsRegular() {
				return fail(ExitUsage, fmt.Errorf("version generation requires a regular .gh-flarebyte.cue file"))
			}
			cfg, err := config.Load(configPath)
			if err != nil {
				return fail(ExitUsage, err)
			}
			if cfg.Build.Language != "go" || cfg.Build.Mode != "binary" {
				return fail(ExitUsage, fmt.Errorf("version generate currently supports Go binary mode"))
			}
			target := opts.target
			if !cmd.Flags().Changed("target") && len(cfg.Build.Targets) == 1 {
				target = cfg.Build.Targets[0]
			}
			if !contains(cfg.Build.Targets, target) {
				return fail(ExitUsage, fmt.Errorf("select a configured build target with --target"))
			}
			goos, goarch, err := splitTarget(target)
			if err != nil {
				return fail(ExitUsage, err)
			}
			path := cfg.Build.VersionInfoPath
			if path == "" {
				path = defaultGoMetadataPath
			}
			root, err := filepath.EvalSymlinks(filepath.Dir(configPath))
			if err != nil {
				return fail(ExitFailure, err)
			}
			packageName, err := goMetadataDestination(root, path)
			if err != nil {
				return fail(ExitFailure, err)
			}
			verified, date, err := resolveGenerationSource(cmd.Context(), root, path, opts)
			if err != nil {
				return fail(ExitFailure, err)
			}
			version, err := resolveReleaseVersion(cfg.Release, func(source string) (string, error) {
				if !filepath.IsLocal(source) {
					return "", fmt.Errorf("version generation requires a repository-relative release.versionSource")
				}
				sourcePath := filepath.Join(root, source)
				resolved, err := filepath.EvalSymlinks(sourcePath)
				if err != nil {
					return "", err
				}
				relative, err := filepath.Rel(root, resolved)
				if err != nil || !filepath.IsLocal(relative) {
					return "", fmt.Errorf("release.versionSource is outside the source tree")
				}
				return resolveVersionFromSource(sourcePath)
			})
			if err != nil {
				return fail(ExitFailure, err)
			}
			if date == "" {
				date = time.Now().UTC().Format(metadataDateLayout)
			}
			record := buildmetadata.Record{
				Version: version, Commit: opts.commit, Date: date,
				Target: buildmetadata.Target{Model: "native", OS: goos, Arch: goarch},
			}
			data, err := buildmetadata.RenderGo(packageName, record)
			if err != nil {
				return fail(ExitFailure, err)
			}
			if err := writeGoMetadata(root, path, packageName, data); err != nil {
				return fail(ExitFailure, err)
			}
			fmt.Fprintf(stdout, "Generated %s (source commit %s).\n", path, verified)
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.commit, "commit", "", "Full source commit ID")
	cmd.Flags().StringVar(&opts.date, "date", "", "UTC timestamp override")
	cmd.Flags().StringVar(&opts.target, "target", "", "One configured build target")
	cmd.Flags().BoolVar(&opts.githubActions, "github-actions", false, "Use the verified GitHub Actions checkout commit")
	return cmd
}

func resolveGenerationSource(ctx context.Context, root, path string, opts versionGenerateOptions) (string, string, error) {
	// A broken checkout is not a source export. Also detect linked worktrees.
	for dir := root; ; dir = filepath.Dir(dir) {
		_, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil {
			break
		}
		if !os.IsNotExist(err) {
			return "", "", err
		}
		if dir == filepath.Dir(dir) {
			if opts.githubActions {
				return "", "", fmt.Errorf("--github-actions requires a Git checkout")
			}
			return opts.commit + " supplied by caller", opts.date, nil
		}
	}

	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES"} {
		if _, set := os.LookupEnv(name); set {
			return "", "", fmt.Errorf("unset %s before resolving checkout provenance", name)
		}
	}
	git := diffGit{ctx: ctx, root: root, config: []string{"--no-replace-objects"}}
	gitRoot, err := git.text("rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", err
	}
	if gitRoot != root {
		return "", "", fmt.Errorf("run version generate at the Git checkout root")
	}
	head, err := git.text("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", "", err
	}
	if head != opts.commit {
		return "", "", fmt.Errorf("source commit does not match checkout HEAD")
	}
	if err := git.disableFilters(); err != nil {
		return "", "", err
	}
	if err := validateGenerationCheckout(git, path); err != nil {
		return "", "", err
	}
	if opts.date != "" {
		return head, opts.date, nil
	}
	value, err := git.text("show", "-s", "--format=%cI", head)
	if err != nil {
		return "", "", err
	}
	date, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "", "", fmt.Errorf("invalid commit committer timestamp: %w", err)
	}
	return head, date.UTC().Format(metadataDateLayout), nil
}
