// purpose: Verify build command target selection, library validation, artifacts, and diagnostics.
package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flarebyte/gh-flarebyte/internal/config"
)

func setupBuildTargetAndPackagingStubs(t *testing.T) {
	t.Helper()
	oldBuildTargetBinary := buildTargetBinary
	oldPackageBinary := packageBinary
	t.Cleanup(func() {
		buildTargetBinary = oldBuildTargetBinary
		packageBinary = oldPackageBinary
	})
	buildTargetBinary = func(target string, outputPath string, mainPackage string, _ config.CGOConfig) error {
		return os.WriteFile(outputPath, []byte("binary-"+target), 0o755)
	}
	packageBinary = packageBinaryArchive
}

func TestRunBuildRejectsUnknownConfiguredTargetFilter(t *testing.T) {
	_ = setupTempWorkdirWithConfig(t, testConfigCue())
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"build", "--target", "darwin-arm64"}, &out, &errOut)
	if result.ExitCode != ExitUsage {
		t.Fatalf("expected exit code %d, got %d", ExitUsage, result.ExitCode)
	}
}

func TestRunBuildSuccessWritesChecksumAndSummary(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	_ = setupTempWorkdirWithConfig(t, testConfigCue()+"\ndevOutput: {color: true}\n")
	setupBuildTargetAndPackagingStubs(t)
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"build", "--output-dir", "dist"}, &out, &errOut)
	if result.ExitCode != ExitOK {
		t.Fatalf("expected exit code %d, got %d", ExitOK, result.ExitCode)
	}
	if _, err := os.Stat(filepath.Join("dist", "gh-flarebyte-linux-amd64.tar.gz")); err != nil {
		t.Fatalf("expected artifact: %v", err)
	}
	if !strings.Contains(out.String(), "BUILD \x1b[32mPASS\x1b[0m duration=") {
		t.Fatalf("missing build status: %s", &out)
	}
}

func TestRunBuildUsesConfiguredMainPackage(t *testing.T) {
	cfg := strings.Replace(testConfigCue(), goBinaryBuildFixture, `build: {
	language:     "go"
	mainPackage:  "./cmd/flyb"
	outputDir:    "build"
	checksumFile: "build/checksums.txt"
	targets: [
		"linux-amd64",
	]
}`, 1)
	_ = setupTempWorkdirWithConfig(t, cfg)
	setupBuildTargetAndPackagingStubs(t)
	var gotMainPackage string
	buildTargetBinary = func(target string, outputPath string, mainPackage string, _ config.CGOConfig) error {
		gotMainPackage = mainPackage
		return os.WriteFile(outputPath, []byte("binary-"+target), 0o755)
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"build", "--output-dir", "dist"}, &out, &errOut)
	if result.ExitCode != ExitOK {
		t.Fatalf("expected exit code %d, got %d", ExitOK, result.ExitCode)
	}
	if gotMainPackage != "./cmd/flyb" {
		t.Fatalf("expected configured main package, got %q", gotMainPackage)
	}
}

func TestRunBuildWithoutSuffixUsesTargetSubdirsForMultipleTargets(t *testing.T) {
	cfg := noSuffixBuildConfig()
	_ = setupTempWorkdirWithConfig(t, cfg)
	setupBuildTargetAndPackagingStubs(t)
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"build", "--output-dir", "dist"}, &out, &errOut)
	if result.ExitCode != ExitOK {
		t.Fatalf("expected exit code %d, got %d (%s)", ExitOK, result.ExitCode, errOut.String())
	}
	if _, err := os.Stat(filepath.Join("dist", "linux-amd64", "gh-flarebyte-linux-amd64.tar.gz")); err != nil {
		t.Fatalf("expected linux artifact in target subdir: %v", err)
	}
	if _, err := os.Stat(filepath.Join("dist", "darwin-arm64", "gh-flarebyte-darwin-arm64.tar.gz")); err != nil {
		t.Fatalf("expected darwin artifact in target subdir: %v", err)
	}
}

func TestRunBuildFailureIncludesUnderlyingError(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	_ = setupTempWorkdirWithConfig(t, testConfigCue()+"\ndevOutput: {color: true}\n")
	oldBuildTargetBinary := buildTargetBinary
	t.Cleanup(func() {
		buildTargetBinary = oldBuildTargetBinary
	})
	buildTargetBinary = func(target string, outputPath string, mainPackage string, _ config.CGOConfig) error {
		return errors.New("go: cannot find main module")
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"build"}, &out, &errOut)
	if result.ExitCode != ExitBuildFailure {
		t.Fatalf("expected exit code %d, got %d", ExitBuildFailure, result.ExitCode)
	}
	if !strings.Contains(errOut.String(), "Underlying error: go: cannot find main module") {
		t.Fatalf("expected underlying error in stderr, got: %s", errOut.String())
	}
	if !strings.Contains(errOut.String(), "BUILD \x1b[31mFAIL\x1b[0m duration=") {
		t.Fatalf("missing build status: %s", &errOut)
	}
}

func TestRunBuildFailurePrintsGoEnvAndCommand(t *testing.T) {
	_ = setupTempWorkdirWithConfig(t, testConfigCue())
	oldBuildTargetBinary := buildTargetBinary
	t.Cleanup(func() { buildTargetBinary = oldBuildTargetBinary })
	buildTargetBinary = func(target string, outputPath string, mainPackage string, _ config.CGOConfig) error {
		return &goBuildInvocationError{
			Command: "go build -o out ./cmd/gh-flarebyte",
			Env: []string{
				"GOOS=linux",
				"GOARCH=amd64",
				"CGO_ENABLED=0",
				"CC=",
				"CXX=",
			},
			Stderr: "build constraints exclude all Go files",
			Cause:  errors.New("exit status 1"),
		}
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"build"}, &out, &errOut)
	if result.ExitCode != ExitBuildFailure {
		t.Fatalf("expected build failure, got %d", result.ExitCode)
	}
	if !strings.Contains(errOut.String(), "go_env: GOOS=linux GOARCH=amd64 CGO_ENABLED=0") {
		t.Fatalf("expected go env diagnostics, got: %s", errOut.String())
	}
	if !strings.Contains(errOut.String(), "first_failed_command: go build -o out ./cmd/gh-flarebyte") {
		t.Fatalf("expected command diagnostics, got: %s", errOut.String())
	}
}

func TestRunBuildLibraryModeSuccess(t *testing.T) {
	cfg := strings.Replace(testConfigCue(), goBinaryBuildFixture, `build: {
	language: "go"
	mode:     "library"
	packages: ["./..."]
	runTests: true
}`, 1)
	cfg = withoutReleaseArtifacts(cfg)
	_ = setupTempWorkdirWithConfig(t, cfg)
	oldGoBuildPackages := goBuildPackages
	t.Cleanup(func() { goBuildPackages = oldGoBuildPackages })
	var gotRunTests bool
	goBuildPackages = func(goos string, goarch string, packages []string, runTests bool, _ config.CGOConfig) error {
		gotRunTests = runTests
		return nil
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"build"}, &out, &errOut)
	if result.ExitCode != ExitOK {
		t.Fatalf("expected success, got %d (%s)", result.ExitCode, errOut.String())
	}
	if !gotRunTests {
		t.Fatalf("expected runTests=true in library mode")
	}
}

func TestRunBuildLibraryModePassesCGOConfig(t *testing.T) {
	cfg := strings.Replace(testConfigCue(), goBinaryBuildFixture, `go: {
	cgo: {
		enabled: true
		cc:      "clang"
		cxx:     "clang++"
	}
}

build: {
	language: "go"
	mode:     "library"
	packages: ["./..."]
}`, 1)
	cfg = withoutReleaseArtifacts(cfg)
	_ = setupTempWorkdirWithConfig(t, cfg)
	oldGoBuildPackages := goBuildPackages
	t.Cleanup(func() { goBuildPackages = oldGoBuildPackages })
	var got config.CGOConfig
	goBuildPackages = func(goos string, goarch string, packages []string, runTests bool, cgo config.CGOConfig) error {
		got = cgo
		return nil
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"build"}, &out, &errOut)
	if result.ExitCode != ExitOK {
		t.Fatalf("expected success, got %d (%s)", result.ExitCode, errOut.String())
	}
	if !got.Enabled || got.CC != "clang" || got.CXX != "clang++" {
		t.Fatalf("unexpected cgo config: %+v", got)
	}
}

func TestRunBuildDartLibraryModeSuccess(t *testing.T) {
	cfg := strings.Replace(testConfigCue(), `language:     "go"`, `language:     "dart"`, 1)
	cfg = strings.Replace(cfg, "build: {\n\tlanguage:     \"dart\"", "build: {\n\tlanguage:     \"dart\"\n\tmode:         \"library\"\n\tpackages: [\n\t\t\"./...\",\n\t]\n\trunTests:     true", 1)
	cfg = withoutReleaseArtifacts(cfg)
	_ = setupTempWorkdirWithConfig(t, cfg)
	oldDartBuildPackages := dartBuildPackages
	t.Cleanup(func() {
		dartBuildPackages = oldDartBuildPackages
	})
	called := false
	dartBuildPackages = func(runTests bool) error {
		called = true
		if !runTests {
			t.Fatalf("expected runTests=true")
		}
		return nil
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"build"}, &out, &errOut)
	if result.ExitCode != ExitOK {
		t.Fatalf("expected success, got %d stderr=%s", result.ExitCode, errOut.String())
	}
	if !called {
		t.Fatalf("expected dart build execution")
	}
	if !strings.Contains(out.String(), "Dart library validation passed") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}

func TestRunBuildDartLibraryModeFailure(t *testing.T) {
	cfg := strings.Replace(testConfigCue(), `language:     "go"`, `language:     "dart"`, 1)
	cfg = strings.Replace(cfg, "build: {\n\tlanguage:     \"dart\"", "build: {\n\tlanguage:     \"dart\"\n\tmode:         \"library\"\n\tpackages: [\n\t\t\"./...\",\n\t]", 1)
	cfg = withoutReleaseArtifacts(cfg)
	_ = setupTempWorkdirWithConfig(t, cfg)
	oldDartBuildPackages := dartBuildPackages
	t.Cleanup(func() {
		dartBuildPackages = oldDartBuildPackages
	})
	dartBuildPackages = func(runTests bool) error {
		return errors.New("analyze failed")
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"build"}, &out, &errOut)
	if result.ExitCode != ExitBuildFailure {
		t.Fatalf("expected build failure, got %d stderr=%s", result.ExitCode, errOut.String())
	}
	if !strings.Contains(errOut.String(), "Build failed in library mode during dart pub/analyze/test.") {
		t.Fatalf("unexpected stderr: %s", errOut.String())
	}
}

func withoutReleaseArtifacts(cfg string) string {
	return strings.Replace(cfg, `release: {
	versionSource:    "main.project.yaml"
	tagPrefix:        "v"
	notesMode:        "generate-notes"
	artifactDir:      "build"
	includeChecksums: true
}`, `release: {
	versionSource:    "main.project.yaml"
	tagPrefix:        "v"
	notesMode:        "generate-notes"
	includeArtifacts: false
}`, 1)
}

func noSuffixBuildConfig() string {
	cfg := strings.Replace(testConfigCue(), `targets: [
		"linux-amd64",
	]`, `artifactTargetSuffix: false
	targets: [
		"linux-amd64",
		"darwin-arm64",
	]`, 1)
	cfg = strings.Replace(cfg, `artifactTargetSuffix: true`, `artifactTargetSuffix: false`, 1)
	return cfg
}

const goBinaryBuildFixture = `build: {
	language:     "go"
	outputDir:    "build"
	checksumFile: "build/checksums.txt"
	targets: [
		"linux-amd64",
	]
}`
