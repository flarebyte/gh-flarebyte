// purpose: Build and verify Go executables from isolated generated-metadata inputs.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/flarebyte/gh-flarebyte/internal/buildmetadata"
	"github.com/flarebyte/gh-flarebyte/internal/config"
)

func runBuildWithVersion(ctx context.Context, target, outputOverride string, opts versionGenerateOptions, stdout, stderr io.Writer) (result Result) {
	start := time.Now()
	cfg, usage := loadConfigOrUsage(stderr)
	defer func() { printDevResult(stdout, stderr, cfg, "build", start, result) }()
	if usage != nil {
		return *usage
	}
	fail := func(code int, err error) Result {
		fmt.Fprintln(stderr, err)
		return Result{ExitCode: code, Err: err}
	}
	if cfg.Build.Language != "go" || cfg.Build.Mode != "binary" {
		return fail(ExitUsage, fmt.Errorf("--generate-version currently supports Go binary mode"))
	}
	targets := cfg.Build.Targets
	if target != "" {
		if !contains(targets, target) {
			return fail(ExitUsage, fmt.Errorf("invalid --target %q: not present in build.targets", target))
		}
		targets = []string{target}
	}
	seen := make(map[string]bool, len(targets))
	for _, selected := range targets {
		if seen[selected] {
			return fail(ExitUsage, fmt.Errorf("duplicate configured target %q", selected))
		}
		seen[selected] = true
	}
	if !filepath.IsLocal(cfg.Build.MainPackage) || filepath.Base(cfg.Project.Repo) != cfg.Project.Repo || !filepath.IsLocal(cfg.Project.Repo) {
		return fail(ExitUsage, fmt.Errorf("generated builds require a local Go main package and a safe artifact name"))
	}
	configPath, err := config.ResolvePath("")
	if err != nil {
		return fail(ExitFailure, err)
	}
	generation, err := resolveGoGeneration(ctx, cfg, configPath, opts, false)
	if err != nil {
		return fail(ExitUsage, err)
	}
	output := cfg.Build.OutputDir
	if outputOverride != "" {
		output = outputOverride
	}
	checksum := resolveChecksumPath(cfg.Build.ChecksumFile, outputOverride)
	if err := buildVerifiedGoTargets(ctx, cfg, generation, targets, output, checksum); err != nil {
		return fail(ExitBuildFailure, err)
	}
	fmt.Fprintf(stdout, "Build complete: %d targets written to %s/ with checksums in %s.\n", len(targets), output, checksum)
	return Result{ExitCode: ExitOK}
}

func buildVerifiedGoTargets(ctx context.Context, cfg config.Config, generation goGeneration, targets []string, output, checksum string) error {
	output, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	checksum, err = filepath.Abs(checksum)
	if err != nil {
		return err
	}
	output, err = physicalBuildPath(output)
	if err != nil {
		return err
	}
	checksum, err = physicalBuildPath(checksum)
	if err != nil {
		return err
	}
	if err := checkBuildOutput(generation, output, checksum); err != nil {
		return err
	}
	if overlapsBuildPath(checksum, output) {
		return fmt.Errorf("build checksum path cannot contain the output directory")
	}
	if info, err := os.Stat(checksum); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("build checksum destination is not a regular file")
	}
	if generation.tracked == nil && (overlapsBuildPath(generation.root, output) || overlapsBuildPath(generation.root, checksum)) {
		return fmt.Errorf("generated builds from a source export require outputs outside the source tree")
	}
	outputLock := filepath.Join(output, ".flarebyte-build.lock")
	checksumLock := checksum + ".flarebyte-build.lock"
	if overlapsBuildPath(outputLock, checksum) || overlapsBuildPath(checksumLock, output) {
		return fmt.Errorf("build output conflicts with a reserved lock path")
	}
	if err := checkBuildOutput(generation, outputLock, checksumLock); err != nil {
		return err
	}
	releaseOutput, err := lockBuildDestination(outputLock)
	if err != nil {
		return err
	}
	defer releaseOutput()
	releaseChecksum, err := lockBuildDestination(checksumLock)
	if err != nil {
		return err
	}
	defer releaseChecksum()
	scratch, err := os.MkdirTemp("", "flarebyte-version-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	scratch, err = filepath.EvalSymlinks(scratch)
	if err != nil {
		return err
	}
	if generation.tracked == nil && withinBuildRoot(generation.root, scratch) {
		return fmt.Errorf("temporary build directory must be outside the source export")
	}
	artifactsDir := filepath.Join(scratch, "artifacts")
	var artifacts []string
	legacyFlags := goLinkBuildFlags(generation.record.Version, generation.record.Commit[:12],
		currentTimeUTC().Format(time.RFC3339), currentGoVersion())
	for index, target := range targets {
		root := filepath.Join(scratch, fmt.Sprintf("source-%d", index))
		if err := snapshotGoSource(generation, root, output, checksum); err != nil {
			return err
		}
		binary := filepath.Join(scratch, fmt.Sprintf("executable-%d", index))
		if err := compileVerifiedGoTarget(ctx, cfg, generation, root, target, binary, legacyFlags); err != nil {
			return fmt.Errorf("build target %s: %w", target, err)
		}
		packaged, err := packageTargetBinary(cfg, targets, target, binary, artifactsDir)
		if err != nil {
			return err
		}
		artifacts = append(artifacts, packaged...)
	}
	stagedChecksum := filepath.Join(scratch, "checksums")
	if _, err := writeArtifactChecksums(artifacts, artifactsDir, stagedChecksum); err != nil {
		return err
	}
	return publishVerifiedGoArtifacts(generation, artifacts, artifactsDir, stagedChecksum, output, checksum)
}

func compileVerifiedGoTarget(ctx context.Context, cfg config.Config, generation goGeneration, root, target, binary, legacyFlags string) error {
	goos, arch, err := splitTarget(target)
	if err != nil {
		return err
	}
	record := generation.record
	record.Target = buildmetadata.Target{Model: "native", OS: goos, Arch: arch}
	data, err := buildmetadata.RenderGo(generation.packageName, record)
	if err != nil {
		return err
	}
	if err := writeGoMetadata(root, generation.path, generation.packageName, data); err != nil {
		return err
	}

	env := buildGoEnv(goos, arch, cfg.Go.CGO)
	settings, err := goSnapshotCommand(ctx, root, env, "env", "-json", "GOFLAGS", "GOMOD", "GOWORK")
	if err != nil {
		return err
	}
	var goEnv struct{ GOFLAGS, GOMOD, GOWORK string }
	if err := json.Unmarshal(settings, &goEnv); err != nil {
		return fmt.Errorf("read Go build settings: %w", err)
	}
	if goEnv.GOWORK != "" && goEnv.GOWORK != "off" {
		if !withinBuildRoot(root, goEnv.GOWORK) {
			return fmt.Errorf("active Go workspace is outside the verified source snapshot")
		}
	} else if !withinBuildRoot(root, goEnv.GOMOD) {
		return fmt.Errorf("generated builds require a Go module in the verified source snapshot")
	}
	tags := buildmetadata.GoBuildTag
	if strings.ContainsAny(goEnv.GOFLAGS, "\"'") {
		return fmt.Errorf("quoted GOFLAGS are unsupported for generated builds")
	}
	for _, flag := range strings.Fields(goEnv.GOFLAGS) {
		key, value, _ := strings.Cut(strings.TrimLeft(flag, "-"), "=")
		switch key {
		case "overlay", "modfile", "toolexec", "o", "C":
			return fmt.Errorf("GOFLAGS option %q is incompatible with an isolated generated build", key)
		case "tags":
			if value == "" {
				return fmt.Errorf("generated builds require comma-separated GOFLAGS build tags")
			}
			tags = value + "," + buildmetadata.GoBuildTag
		}
	}
	tagOption := "-tags=" + tags
	graph, err := goSnapshotCommand(ctx, root, env, "list", "-deps", tagOption,
		"-json=Dir,Name,GoFiles,DepOnly,Module", "--", cfg.Build.MainPackage)
	if err != nil {
		return err
	}
	if err := verifyGoBuildGraph(root, generation.path, graph); err != nil {
		return err
	}
	if !cfg.Go.CGO.Enabled {
		probeEnv := append(env[:len(env):len(env)], "CGO_ENABLED=1")
		const cgoFormat = "{{if and .CgoFiles (not .Standard)}}{{.ImportPath}}{{end}}"
		if dependencies, err := goSnapshotCommand(ctx, root, probeEnv, "list", "-deps", tagOption, "-f", cgoFormat, "--", cfg.Build.MainPackage); err == nil {
			if name, _, _ := strings.Cut(strings.TrimSpace(string(dependencies)), "\n"); name != "" {
				return fmt.Errorf("go.cgo.enabled=false but build uses CGO dependency %q", name)
			}
		}
	}
	if _, err := goSnapshotCommand(ctx, root, env, "build", tagOption, "-ldflags", legacyFlags, "-o", binary, "--", cfg.Build.MainPackage); err != nil {
		return fmt.Errorf("%w\n%s", err, formatGoBuildFailure(err, target, cfg.Go.CGO))
	}
	return buildmetadata.VerifyGoBinary(binary, record)
}

func verifyGoBuildGraph(root, generatedPath string, graph []byte) error {
	type module struct {
		Dir, Version string
		Main         bool
		Replace      *module
	}
	decoder := json.NewDecoder(bytes.NewReader(graph))
	topLevel := 0
	found := false
	generated := filepath.Join(root, filepath.FromSlash(generatedPath))
	for decoder.More() {
		var pkg struct {
			Dir, Name string
			GoFiles   []string
			DepOnly   bool
			Module    *module
		}
		if err := decoder.Decode(&pkg); err != nil {
			return fmt.Errorf("decode Go build graph: %w", err)
		}
		if !pkg.DepOnly {
			topLevel++
			if pkg.Name != "main" || !withinBuildRoot(root, pkg.Dir) {
				return fmt.Errorf("generated builds require a main package inside the verified source snapshot")
			}
		}
		if pkg.Module != nil {
			m := pkg.Module
			if m.Main && !withinBuildRoot(root, m.Dir) ||
				m.Replace != nil && m.Replace.Version == "" && !withinBuildRoot(root, m.Replace.Dir) {
				return fmt.Errorf("local Go dependency %q is outside the verified source snapshot", pkg.Dir)
			}
		}
		if pkg.Dir == filepath.Dir(generated) && contains(pkg.GoFiles, filepath.Base(generated)) {
			found = true
		}
	}
	if topLevel != 1 {
		return fmt.Errorf("generated builds require exactly one main package")
	}
	if !found {
		return fmt.Errorf("the selected Go main package does not compile %q", generatedPath)
	}
	return nil
}

func goSnapshotCommand(ctx context.Context, root string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir, cmd.Env = root, env
	output, err := cmd.Output()
	if err != nil {
		if failure, ok := err.(*exec.ExitError); ok {
			return nil, goBuildError(err, "go "+strings.Join(args, " "), env, string(failure.Stderr))
		}
		return nil, err
	}
	return output, nil
}
