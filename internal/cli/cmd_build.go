// purpose: Execute the configured build workflow to produce target artifacts and checksums.
// responsibilities: Validate build arguments/config; iterate targets; build/package binaries; emit checksum and summary output.
// architecture notes: Build metadata is hydrated before compilation so produced binaries report version info even when the running extension binary was built in dev mode.
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/flarebyte/gh-flarebyte/internal/config"
)

func envValue(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix)
		}
	}
	return ""
}

func formatGoBuildFailure(err error, target string, cgoCfg config.CGOConfig) string {
	lines := []string{
		fmt.Sprintf("target=%s", target),
		fmt.Sprintf("effective_cgo=%t", cgoCfg.Enabled),
	}
	if e, ok := err.(*goBuildInvocationError); ok {
		lines = append(lines,
			fmt.Sprintf("go_env: GOOS=%s GOARCH=%s CGO_ENABLED=%s CC=%s CXX=%s",
				envValue(e.Env, "GOOS"),
				envValue(e.Env, "GOARCH"),
				envValue(e.Env, "CGO_ENABLED"),
				envValue(e.Env, "CC"),
				envValue(e.Env, "CXX"),
			),
			fmt.Sprintf("first_failed_command: %s", e.Command),
		)
	}
	return strings.Join(lines, "\n")
}

func runBuild(targetFilter, outputDirOverride string, stdout, stderr io.Writer) (result Result) {
	start := time.Now()
	cfg, usage := loadConfigOrUsage(stderr)
	defer func() { printDevResult(stdout, stderr, cfg, "build", start, result) }()
	if usage != nil {
		return *usage
	}
	if cfg.Build.Language == "kotlin" {
		return runKotlinBuild(cfg, targetFilter, outputDirOverride, stdout, stderr)
	}
	if cfg.Build.Language == "typescript" {
		return runTypeScriptBuild(cfg, targetFilter, outputDirOverride, stdout, stderr)
	}
	if cfg.Build.Language == "swift" {
		return runSwiftBuild(cfg, targetFilter, outputDirOverride, stdout, stderr)
	}
	if cfg.Build.Language == "rust" {
		return runRustBuild(cfg, targetFilter, outputDirOverride, stdout, stderr)
	}
	if cfg.Build.Language == "python" {
		if targetFilter != "" {
			err := fmt.Errorf(`--target is not supported for build.language "python"`)
			_, _ = fmt.Fprintln(stderr, err)
			return Result{ExitCode: ExitUsage, Err: err}
		}
		artifacts, err := buildPythonPackage(cfg, outputDirOverride, stderr)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return Result{ExitCode: ExitBuildFailure, Err: err}
		}
		_, _ = fmt.Fprintf(stdout, "Build complete: Python wheel and source distribution written to %s with checksums in %s.\n", filepath.Dir(artifacts[0]), artifacts[len(artifacts)-1])
		return Result{ExitCode: ExitOK}
	}
	if cfg.Build.Language == "dart" {
		if cfg.Build.Mode != "library" {
			err := fmt.Errorf(`build.language "dart" currently supports build.mode "library" only`)
			_, _ = fmt.Fprintln(stderr, err.Error())
			return Result{ExitCode: ExitUsage, Err: err}
		}
		if targetFilter != "" {
			err := fmt.Errorf(`--target is not supported for build.language "dart"`)
			_, _ = fmt.Fprintln(stderr, err.Error())
			return Result{ExitCode: ExitUsage, Err: err}
		}
		hydrateBuildInfo(cfg.Release)
		if err := dartBuildPackages(cfg.Build.RunTests); err != nil {
			_, _ = fmt.Fprintf(stderr, "Build failed in library mode during dart pub/analyze/test.\n%s\n", err.Error())
			return Result{ExitCode: ExitBuildFailure, Err: err}
		}
		_, _ = fmt.Fprintln(stdout, "Build complete: Dart library validation passed.")
		return Result{ExitCode: ExitOK}
	}
	if cfg.Build.Language != "go" {
		err := fmt.Errorf("build.language %q is not supported yet. Supported values: go, dart, python, rust, swift, typescript, kotlin", cfg.Build.Language)
		_, _ = fmt.Fprintln(stderr, err.Error())
		return Result{ExitCode: ExitUsage, Err: err}
	}
	hydrateBuildInfo(cfg.Release)
	if cfg.Build.Mode == "library" {
		var goos string
		var goarch string
		if targetFilter != "" {
			var splitErr error
			goos, goarch, splitErr = splitTarget(targetFilter)
			if splitErr != nil {
				err := fmt.Errorf("invalid --target %q: expected os-arch format such as linux-amd64", targetFilter)
				_, _ = fmt.Fprintln(stderr, err.Error())
				return Result{ExitCode: ExitUsage, Err: err}
			}
		}
		if !cfg.Go.CGO.Enabled {
			cgoPkgs, depErr := detectCGODependencies(goos, goarch, cfg.Build.Packages)
			if depErr == nil && len(cgoPkgs) > 0 {
				err := fmt.Errorf("build policy error: go.cgo.enabled=false but build uses CGO dependency %q", cgoPkgs[0])
				_, _ = fmt.Fprintf(stderr, "%s\n", err.Error())
				return Result{ExitCode: ExitBuildFailure, Err: err}
			}
		}
		if err := goBuildPackages(goos, goarch, cfg.Build.Packages, cfg.Build.RunTests, cfg.Go.CGO); err != nil {
			msg := "Build failed in library mode during go build/go test."
			if targetFilter != "" {
				msg = fmt.Sprintf("Build failed in library mode for target %s during go build/go test.", targetFilter)
			}
			targetName := "all"
			if targetFilter != "" {
				targetName = targetFilter
			}
			_, _ = fmt.Fprintf(stderr, "%s\n%s\n", msg, formatGoBuildFailure(err, targetName, cfg.Go.CGO))
			return Result{ExitCode: ExitBuildFailure, Err: err}
		}
		if targetFilter != "" {
			_, _ = fmt.Fprintf(stdout, "Build complete: library compile verification passed for target %s.\n", targetFilter)
		} else {
			_, _ = fmt.Fprintln(stdout, "Build complete: library compile verification passed.")
		}
		return Result{ExitCode: ExitOK}
	}
	targets := cfg.Build.Targets
	if targetFilter != "" {
		if !contains(targets, targetFilter) {
			err := fmt.Errorf("invalid --target %q: not present in build.targets", targetFilter)
			_, _ = fmt.Fprintln(stderr, err.Error())
			return Result{ExitCode: ExitUsage, Err: err}
		}
		targets = []string{targetFilter}
	}
	outputDir := cfg.Build.OutputDir
	if outputDirOverride != "" {
		outputDir = outputDirOverride
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		_, _ = fmt.Fprintln(stderr, err.Error())
		return Result{ExitCode: ExitFailure, Err: err}
	}
	tmpDir := filepath.Join(outputDir, ".tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		_, _ = fmt.Fprintln(stderr, err.Error())
		return Result{ExitCode: ExitFailure, Err: err}
	}
	type artifactDigest struct {
		Name string
		SHA  string
	}
	digests := make([]artifactDigest, 0, len(targets))
	for _, target := range targets {
		goos, goarch, err := splitTarget(target)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return Result{ExitCode: ExitUsage, Err: err}
		}
		binBase := fmt.Sprintf("%s-%s-%s", cfg.Project.Repo, goos, goarch)
		binName := binBase
		if goos == "windows" {
			binName += ".exe"
		}
		binPath := filepath.Join(tmpDir, binName)
		archiveBinaryName := cfg.Project.Repo
		if goos == "windows" {
			archiveBinaryName += ".exe"
		}
		if !cfg.Go.CGO.Enabled {
			cgoPkgs, depErr := detectCGODependencies(goos, goarch, []string{cfg.Build.MainPackage})
			if depErr == nil && len(cgoPkgs) > 0 {
				err := fmt.Errorf("build policy error for %s: go.cgo.enabled=false but build uses CGO dependency %q", target, cgoPkgs[0])
				_, _ = fmt.Fprintln(stderr, err.Error())
				return Result{ExitCode: ExitBuildFailure, Err: err}
			}
		}
		if err := buildTargetBinary(target, binPath, cfg.Build.MainPackage, cfg.Go.CGO); err != nil {
			msg := fmt.Sprintf("Build failed for %s during go build. Re-run with --target %s to isolate the failure.", target, target)
			_, _ = fmt.Fprintf(stderr, "%s\n%s\nUnderlying error: %v\n", msg, formatGoBuildFailure(err, target, cfg.Go.CGO), err)
			return Result{ExitCode: ExitBuildFailure, Err: err}
		}
		artifactBase := cfg.Project.Repo
		if cfg.Build.ArtifactTargetSuffix || len(targets) > 1 {
			artifactBase = binBase
		}
		artifactName := artifactBase + ".tar.gz"
		if goos == "windows" {
			artifactName = artifactBase + ".zip"
		}
		artifactRelPath := artifactName
		if !cfg.Build.ArtifactTargetSuffix && len(targets) > 1 {
			artifactRelPath = filepath.Join(target, artifactName)
		}
		artifactPath := filepath.Join(outputDir, artifactRelPath)
		if err := os.MkdirAll(filepath.Dir(artifactPath), 0o755); err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return Result{ExitCode: ExitFailure, Err: err}
		}
		if err := packageBinary(binPath, target, artifactPath, archiveBinaryName); err != nil {
			_, _ = fmt.Fprintf(stderr, "Build failed for %s during packaging. Re-run with --target %s to isolate the failure.\n", target, target)
			return Result{ExitCode: ExitBuildFailure, Err: err}
		}
		// Also publish a GH-extension installable binary asset name.
		releaseBinName := binBase
		if goos == "windows" {
			releaseBinName += ".exe"
		}
		releaseBinRelPath := releaseBinName
		if !cfg.Build.ArtifactTargetSuffix && len(targets) > 1 {
			releaseBinRelPath = filepath.Join(target, releaseBinName)
		}
		releaseBinPath := filepath.Join(outputDir, releaseBinRelPath)
		if err := copyFile(binPath, releaseBinPath, 0o755); err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return Result{ExitCode: ExitBuildFailure, Err: err}
		}
		sum, err := sha256File(artifactPath)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return Result{ExitCode: ExitBuildFailure, Err: err}
		}
		digests = append(digests, artifactDigest{Name: artifactRelPath, SHA: sum})
		binSum, err := sha256File(releaseBinPath)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return Result{ExitCode: ExitBuildFailure, Err: err}
		}
		digests = append(digests, artifactDigest{Name: releaseBinRelPath, SHA: binSum})
	}
	sort.Slice(digests, func(i, j int) bool { return digests[i].Name < digests[j].Name })
	checksumPath := resolveChecksumPath(cfg.Build.ChecksumFile, outputDirOverride)
	if err := os.MkdirAll(filepath.Dir(checksumPath), 0o755); err != nil {
		_, _ = fmt.Fprintln(stderr, err.Error())
		return Result{ExitCode: ExitFailure, Err: err}
	}
	var b strings.Builder
	for _, d := range digests {
		b.WriteString(d.SHA)
		b.WriteString("  ")
		b.WriteString(d.Name)
		b.WriteString("\n")
	}
	if err := os.WriteFile(checksumPath, []byte(b.String()), 0o644); err != nil {
		_, _ = fmt.Fprintln(stderr, err.Error())
		return Result{ExitCode: ExitFailure, Err: err}
	}
	_, _ = fmt.Fprintf(stdout, "Build complete: %d targets written to %s/ with checksums in %s.\n", len(targets), outputDir, checksumPath)
	return Result{ExitCode: ExitOK}
}
