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
	var artifact string
	cmd := &cobra.Command{
		Use: "generate", Short: "Generate build metadata source for a configured artifact", Args: noExtraArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fail := func(code int, err error) error {
				fmt.Fprintln(stderr, err)
				return exitCodeError{code: code, err: err}
			}
			if err := opts.resolveFlags(cmd); err != nil {
				return fail(ExitUsage, err)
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
			if cfg.Build.Language == "python" {
				if cmd.Flags().Changed("target") || (artifact != "wheel" && artifact != "sdist") {
					return fail(ExitUsage, fmt.Errorf("Python generation requires --artifact wheel or sdist and does not accept --target"))
				}
				if err := generatePythonMetadata(cmd.Context(), cfg, configPath, opts, artifact, stdout); err != nil {
					return fail(ExitFailure, err)
				}
				return nil
			}
			if cmd.Flags().Changed("artifact") {
				return fail(ExitUsage, fmt.Errorf("--artifact is only supported for Python generation"))
			}
			if cfg.Build.Language != "go" || cfg.Build.Mode != "binary" {
				return fail(ExitUsage, fmt.Errorf("version generate supports Go binary and Python package modes"))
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
			generation, err := resolveGoGeneration(cmd.Context(), cfg, configPath, opts, true)
			if err != nil {
				return fail(ExitFailure, err)
			}
			record := generation.record
			record.Target = buildmetadata.NativeTarget(goos, goarch)
			data, err := buildmetadata.RenderGo(generation.packageName, record)
			if err != nil {
				return fail(ExitFailure, err)
			}
			if err := writeGoMetadata(generation.root, generation.path, generation.packageName, data); err != nil {
				return fail(ExitFailure, err)
			}
			fmt.Fprintf(stdout, "Generated %s (source commit %s).\n", generation.path, generation.source)
			return nil
		},
	}
	opts.bindFlags(cmd)
	cmd.Flags().StringVar(&opts.target, "target", "", "One configured build target")
	cmd.Flags().StringVar(&artifact, "artifact", "", "Python artifact kind: wheel or sdist")
	return cmd
}

func (opts *versionGenerateOptions) bindFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&opts.commit, "commit", "", "Full source commit ID")
	cmd.Flags().StringVar(&opts.date, "date", "", "UTC timestamp override")
	cmd.Flags().BoolVar(&opts.githubActions, "github-actions", false, "Use the verified GitHub Actions checkout commit")
}

func (opts *versionGenerateOptions) resolveFlags(cmd *cobra.Command) error {
	if cmd.Flags().Changed("commit") == opts.githubActions {
		return fmt.Errorf("specify exactly one of --commit or --github-actions")
	}
	if opts.githubActions {
		if os.Getenv("GITHUB_ACTIONS") != "true" {
			return fmt.Errorf("--github-actions requires a GitHub Actions checkout")
		}
		opts.commit = os.Getenv("GITHUB_SHA")
	}
	if !fullCommitID.MatchString(opts.commit) {
		return fmt.Errorf("a full lowercase Git commit ID is required")
	}
	if cmd.Flags().Changed("date") {
		date, err := time.Parse(metadataDateLayout, opts.date)
		if err != nil || date.Format(metadataDateLayout) != opts.date {
			return fmt.Errorf("--date requires a UTC timestamp in YYYY-MM-DDTHH:MM:SSZ format")
		}
	}
	return nil
}

type metadataGeneration struct {
	root, path, packageName, source string
	excludeTree                     string
	record                          buildmetadata.Record
	tracked                         []string
}

func resolveGoGeneration(ctx context.Context, cfg config.Config, configPath string, opts versionGenerateOptions, standalone bool) (metadataGeneration, error) {
	path := cfg.Build.VersionInfoPath
	if path == "" {
		path = defaultGoMetadataPath
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(configPath))
	if err != nil {
		return metadataGeneration{}, err
	}
	packageName, err := goMetadataDestination(root, path)
	if err != nil {
		return metadataGeneration{}, err
	}
	generation, err := resolveArtifactGeneration(ctx, cfg, configPath, root, path, opts, standalone)
	generation.packageName = packageName
	return generation, err
}

func resolveArtifactGeneration(ctx context.Context, cfg config.Config, configPath, root, path string, opts versionGenerateOptions, standalone bool) (metadataGeneration, error) {
	var generation metadataGeneration
	info, err := os.Lstat(configPath)
	if err != nil {
		return generation, err
	}
	if !info.Mode().IsRegular() {
		return generation, fmt.Errorf("version generation requires a regular .gh-flarebyte.cue file")
	}
	source, date, tracked, err := resolveGenerationSource(ctx, root, path, opts, standalone)
	if err != nil {
		return generation, err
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
		if tracked != nil && !contains(tracked, filepath.ToSlash(relative)) {
			return "", fmt.Errorf("release.versionSource is not tracked")
		}
		return resolveVersionFromSource(sourcePath)
	})
	if err != nil {
		return generation, err
	}
	if date == "" {
		date = time.Now().UTC().Format(metadataDateLayout)
	}
	return metadataGeneration{
		root: root, path: path, source: source, tracked: tracked,
		record: buildmetadata.Record{Version: version, Commit: opts.commit, Date: date},
	}, nil
}

func resolveGenerationSource(ctx context.Context, root, path string, opts versionGenerateOptions, standalone bool) (string, string, []string, error) {
	// A broken checkout is not a source export. Also detect linked worktrees.
	for dir := root; ; dir = filepath.Dir(dir) {
		_, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil {
			break
		}
		if !os.IsNotExist(err) {
			return "", "", nil, err
		}
		if dir == filepath.Dir(dir) {
			if opts.githubActions {
				return "", "", nil, fmt.Errorf("--github-actions requires a Git checkout")
			}
			return opts.commit + " supplied by caller", opts.date, nil, nil
		}
	}

	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES"} {
		if _, set := os.LookupEnv(name); set {
			return "", "", nil, fmt.Errorf("unset %s before resolving checkout provenance", name)
		}
	}
	git := diffGit{ctx: ctx, root: root, config: []string{"--no-replace-objects"}}
	gitRoot, err := git.text("rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", nil, err
	}
	if gitRoot != root {
		return "", "", nil, fmt.Errorf("run version generate at the Git checkout root")
	}
	head, err := git.text("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", "", nil, err
	}
	if head != opts.commit {
		return "", "", nil, fmt.Errorf("source commit does not match checkout HEAD")
	}
	if err := git.disableFilters(); err != nil {
		return "", "", nil, err
	}
	tracked, err := validateGenerationCheckout(git, path, standalone)
	if err != nil {
		return "", "", nil, err
	}
	if opts.date != "" {
		return head, opts.date, tracked, nil
	}
	value, err := git.text("show", "-s", "--format=%cI", head)
	if err != nil {
		return "", "", nil, err
	}
	date, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "", "", nil, fmt.Errorf("invalid commit committer timestamp: %w", err)
	}
	return head, date.UTC().Format(metadataDateLayout), tracked, nil
}
