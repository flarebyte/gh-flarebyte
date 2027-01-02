// purpose: Generate and package Python metadata from isolated source snapshots.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/flarebyte/gh-flarebyte/internal/buildmetadata"
	"github.com/flarebyte/gh-flarebyte/internal/config"
	"github.com/pelletier/go-toml/v2"
)

const pythonGeneratedModule = "_build_info_generated.py"
const pythonStandaloneRoot = ".flarebyte/build-info/python"

var pythonStableVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var pythonImportName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var pythonProjectName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
var runPythonSnapshot = pythonSnapshotCommand

type pythonMetadataProject struct {
	name, version, modulePath string
}

func resolvePythonGeneration(ctx context.Context, cfg config.Config, configPath string, opts versionGenerateOptions) (metadataGeneration, pythonMetadataProject, error) {
	var generation metadataGeneration
	root, err := filepath.EvalSymlinks(filepath.Dir(configPath))
	if err != nil {
		return generation, pythonMetadataProject{}, err
	}
	project, err := loadPythonMetadataProject(root, cfg.Build.VersionInfoPath)
	if err != nil {
		return generation, project, err
	}
	generation, err = resolveArtifactGeneration(ctx, cfg, configPath, root, project.modulePath, opts, false)
	if err != nil {
		return generation, project, err
	}
	if generation.record.Version != project.version {
		return generation, project, fmt.Errorf("release version %q differs from Python project version %q", generation.record.Version, project.version)
	}
	if generation.tracked != nil && (!contains(generation.tracked, "pyproject.toml") ||
		!contains(generation.tracked, path.Join(path.Dir(project.modulePath), "__init__.py"))) {
		return generation, project, fmt.Errorf("Python metadata requires tracked project configuration and package sources")
	}
	for _, tracked := range generation.tracked {
		if tracked == pythonStandaloneRoot || strings.HasPrefix(tracked, pythonStandaloneRoot+"/") {
			return generation, project, fmt.Errorf("standalone Python metadata must stay outside tracked inputs")
		}
	}
	generation.excludeTree = pythonStandaloneRoot
	return generation, project, nil
}

func loadPythonMetadataProject(root, override string) (pythonMetadataProject, error) {
	var project pythonMetadataProject
	if err := checkMetadataPathComponents(root, "pyproject.toml"); err != nil {
		return project, err
	}
	raw, err := os.ReadFile(filepath.Join(root, "pyproject.toml"))
	if err != nil {
		return project, err
	}
	var metadata struct {
		Project struct {
			Name, Version string
		}
		BuildSystem struct {
			Backend string `toml:"build-backend"`
		} `toml:"build-system"`
	}
	if err := toml.Unmarshal(raw, &metadata); err != nil {
		return project, fmt.Errorf("invalid pyproject.toml: %w", err)
	}
	if metadata.BuildSystem.Backend != "hatchling.build" || !pythonProjectName.MatchString(metadata.Project.Name) ||
		!pythonStableVersion.MatchString(metadata.Project.Version) {
		return project, fmt.Errorf("Python metadata requires Hatchling, a valid project name, and a static MAJOR.MINOR.PATCH version")
	}
	project.name, project.version = metadata.Project.Name, metadata.Project.Version
	if override == "" {
		entries, err := os.ReadDir(filepath.Join(root, "src"))
		if err != nil {
			return project, fmt.Errorf("locate the Python src package: %w", err)
		}
		for _, entry := range entries {
			if !entry.IsDir() || !pythonImportName.MatchString(entry.Name()) {
				continue
			}
			initPath := path.Join("src", entry.Name(), "__init__.py")
			if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(initPath))); err == nil && info.Mode().IsRegular() {
				if override != "" {
					return project, fmt.Errorf("multiple Python src packages; set build.versionInfo.path explicitly")
				}
				override = path.Join("src", entry.Name(), pythonGeneratedModule)
			}
		}
	}
	parts := strings.Split(override, "/")
	if len(parts) != 3 || parts[0] != "src" || !pythonImportName.MatchString(parts[1]) || parts[2] != pythonGeneratedModule {
		return project, fmt.Errorf("Python metadata path must be src/<package>/%s", pythonGeneratedModule)
	}
	initPath := path.Join(path.Dir(override), "__init__.py")
	if err := checkMetadataPathComponents(root, initPath); err != nil {
		return project, err
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(initPath))); err != nil {
		return project, fmt.Errorf("locate the selected Python package: %w", err)
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(override))); !os.IsNotExist(err) {
		return project, fmt.Errorf("Python package destination %q must be reserved for staged generation", override)
	}
	project.modulePath = override
	return project, nil
}

func pythonArtifactSource(record buildmetadata.Record, kind string) ([]byte, error) {
	model := "source"
	if kind == "wheel" {
		model = "runtime"
	}
	record.Target = buildmetadata.PythonTarget(model)
	return buildmetadata.RenderPython(record)
}

func generatePythonMetadata(ctx context.Context, cfg config.Config, configPath string, opts versionGenerateOptions, kind string, stdout io.Writer) error {
	generation, _, err := resolvePythonGeneration(ctx, cfg, configPath, opts)
	if err != nil {
		return err
	}
	destination := path.Join(pythonStandaloneRoot, kind, pythonGeneratedModule)
	if generation.tracked != nil {
		if err := checkBuildOutput(generation, filepath.Join(generation.root, filepath.FromSlash(destination))); err != nil {
			return err
		}
		git := diffGit{ctx: ctx, root: generation.root}
		if _, err := git.run("check-ignore", "--quiet", "--", destination); err != nil {
			return fmt.Errorf("generated destination %q must be ignored by Git: %w", destination, err)
		}
	}
	data, err := pythonArtifactSource(generation.record, kind)
	if err != nil {
		return err
	}
	if err := writeMetadataFile(generation.root, destination, buildmetadata.PythonMarker, data); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Generated %s (source commit %s).\n", destination, generation.source)
	return nil
}

func buildVerifiedPythonPackages(ctx context.Context, cfg config.Config, generation metadataGeneration, project pythonMetadataProject, outputOverride string, stderr io.Writer) (string, string, error) {
	output := cfg.Build.OutputDir
	if outputOverride != "" {
		output = outputOverride
	}
	checksum := resolveChecksumPath(cfg.Build.ChecksumFile, outputOverride)
	output, checksum, release, err := reserveVerifiedBuildOutput(generation, output, checksum)
	if err != nil {
		return "", "", err
	}
	defer release()
	scratch, err := os.MkdirTemp("", "flarebyte-python-build-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(scratch)
	scratch, err = filepath.EvalSymlinks(scratch)
	if err != nil {
		return "", "", err
	}
	if generation.tracked == nil && withinBuildRoot(generation.root, scratch) {
		return "", "", fmt.Errorf("temporary build directory must be outside the source export")
	}
	env := buildCommandEnv(cfg, stderr)
	for _, key := range []string{"UV_PROJECT", "UV_WORKING_DIRECTORY", "UV_CONFIG_FILE", "UV_NO_BUILD_ISOLATION", "UV_NO_BUILD_ISOLATION_PACKAGE"} {
		if os.Getenv(key) != "" {
			return "", "", fmt.Errorf("unset %s for an isolated metadata build", key)
		}
	}
	env = append(env, "UV_PROJECT_ENVIRONMENT="+filepath.Join(scratch, "venv"), "PYTHONDONTWRITEBYTECODE=1")
	fresh := filepath.Join(scratch, "verified")
	if err := os.Mkdir(fresh, 0o755); err != nil {
		return "", "", err
	}
	var artifacts []string
	for _, kind := range []string{"wheel", "sdist"} {
		artifact, err := buildPythonMetadataArtifact(ctx, cfg, generation, project, env, scratch, fresh, kind, output, checksum)
		if err != nil {
			return "", "", fmt.Errorf("Python %s: %w", kind, err)
		}
		artifacts = append(artifacts, artifact)
	}
	stagedChecksum := filepath.Join(scratch, "checksums")
	if _, err := writeArtifactChecksums(artifacts, fresh, stagedChecksum); err != nil {
		return "", "", err
	}
	if err := publishVerifiedArtifacts(generation, artifacts, fresh, stagedChecksum, output, checksum); err != nil {
		return "", "", err
	}
	return output, checksum, nil
}

func buildPythonMetadataArtifact(ctx context.Context, cfg config.Config, generation metadataGeneration, project pythonMetadataProject, env []string, scratch, fresh, kind, output, checksum string) (string, error) {
	root := filepath.Join(scratch, "source-"+kind)
	if err := snapshotBuildSource(generation, root, output, checksum); err != nil {
		return "", err
	}
	if err := validatePythonProject(root); err != nil {
		return "", err
	}
	data, err := pythonArtifactSource(generation.record, kind)
	if err != nil {
		return "", err
	}
	if err := writeMetadataFile(root, project.modulePath, buildmetadata.PythonMarker, data); err != nil {
		return "", err
	}
	if kind == "wheel" {
		args := append([]string{"run", "--locked"}, pythonInterpreterCheck()...)
		if err := runPythonSnapshot(ctx, root, env, args...); err != nil {
			return "", err
		}
		if cfg.Build.RunTests {
			report := filepath.Join(scratch, "junit.xml")
			if err := runPythonSnapshot(ctx, root, env, "run", "--locked", "python", "-m", "pytest", "--junit-xml="+report); err != nil {
				return "", err
			}
			reportData, err := os.ReadFile(report)
			if err != nil {
				return "", err
			}
			results, err := parsePythonTests(reportData)
			if err != nil {
				return "", err
			}
			if results.Tests == 0 || results.Failed != 0 {
				return "", fmt.Errorf("pytest report: tests=%d failed=%d; expected passing tests", results.Tests, results.Failed)
			}
		}
	}

	built := filepath.Join(scratch, "built-"+kind)
	if err := runPythonSnapshot(ctx, root, env, "build", "--no-sources", "--"+kind, "--out-dir", built, "."); err != nil {
		return "", err
	}
	return stagePythonMetadataArtifact(built, fresh, project, kind, data)
}

func pythonSnapshotCommand(ctx context.Context, root string, env []string, args ...string) error {
	cmd := exec.CommandContext(ctx, "uv", args...)
	cmd.Dir, cmd.Env = root, env
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("uv %s failed: %w\n%s", args[0], err, strings.TrimSpace(string(output)))
	}
	return nil
}
