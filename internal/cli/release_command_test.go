// purpose: Verify release policy, version tags, and artifact selection.
package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/flarebyte/gh-flarebyte/internal/config"
)

func stubReleaseCaptureArtifacts(t *testing.T, version string, includeTagExists bool, capturedArtifacts *[]string) {
	t.Helper()
	oldFindVersion := findVersion
	oldTagExists := tagExists
	oldCreateRelease := createRelease
	t.Cleanup(func() {
		findVersion = oldFindVersion
		tagExists = oldTagExists
		createRelease = oldCreateRelease
	})
	findVersion = func(sourcePath string) (string, error) { return version, nil }
	tagExists = func(tag string) (bool, error) { return includeTagExists, nil }
	createRelease = func(tag string, artifacts []string, notesMode string, notesFile string, draft bool) error {
		*capturedArtifacts = append([]string{}, artifacts...)
		return nil
	}
}

func TestRunReleaseNotesFileModeRequiresPath(t *testing.T) {
	cfg := strings.Replace(testConfigCue(), `notesMode:        "generate-notes"`, `notesMode:        "notes-file"`, 1)
	_ = setupTempWorkdirWithConfig(t, cfg)
	stubReleaseFlow(t, "1.2.3", false)
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"release"}, &out, &errOut)
	if result.ExitCode != ExitUsage {
		t.Fatalf("expected usage failure")
	}
}

func TestRunReleaseFailsWhenTagExists(t *testing.T) {
	_ = setupTempWorkdirWithConfig(t, testConfigCue())
	stubReleaseFlow(t, "1.2.3", true)
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"release"}, &out, &errOut)
	if result.ExitCode != ExitReleaseFailure {
		t.Fatalf("expected release failure")
	}
}

func TestRunReleaseRejectsDartArtifactsEnabled(t *testing.T) {
	cfg := strings.Replace(testConfigCue(), `language:     "go"`, `language:     "dart"`, 1)
	cfg = strings.Replace(cfg, "build: {\n\tlanguage:     \"dart\"", "build: {\n\tlanguage:     \"dart\"\n\tmode:         \"library\"\n\tpackages: [\n\t\t\"./...\",\n\t]", 1)
	_ = setupTempWorkdirWithConfig(t, cfg)
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"release"}, &out, &errOut)
	if result.ExitCode != ExitUsage {
		t.Fatalf("expected usage failure, got %d stderr=%s", result.ExitCode, errOut.String())
	}
	if !strings.Contains(errOut.String(), `release.includeArtifacts is true`) {
		t.Fatalf("unexpected stderr: %s", errOut.String())
	}
}

func TestRunReleaseSuccess(t *testing.T) {
	_ = setupTempWorkdirWithConfig(t, testConfigCue())
	stubReleaseFlow(t, "1.2.3", false)
	var capturedTag string
	createRelease = func(tag string, artifacts []string, notesMode string, notesFile string, draft bool) error {
		capturedTag = tag
		return nil
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"release", "--draft"}, &out, &errOut)
	if result.ExitCode != ExitOK || capturedTag != "v1.2.3" {
		t.Fatalf("unexpected release result")
	}
}

func TestRunReleaseUsesLiteralVersion(t *testing.T) {
	cue := strings.Replace(testConfigCue(), `versionSource:    "main.project.yaml"`, `version: "1.2.3-rc.1"`, 1)
	setupTempWorkdirWithConfig(t, cue)
	stubReleaseFlow(t, "9.9.9", false)
	findVersion = func(path string) (string, error) {
		t.Fatalf("unexpected version source read: %q", path)
		return "", nil
	}
	var capturedTag string
	createRelease = func(tag string, _ []string, _, _ string, _ bool) error {
		capturedTag = tag
		return nil
	}
	var stderr bytes.Buffer
	result := Run([]string{"release"}, io.Discard, &stderr)
	if result.ExitCode != ExitOK || capturedTag != "v1.2.3-rc.1" {
		t.Fatalf("expected release of literal version, got tag %q, exit code %d: %s", capturedTag, result.ExitCode, stderr.String())
	}
}

func TestRunReleaseDartLibraryNoArtifactsSuccess(t *testing.T) {
	cfg := strings.Replace(testConfigCue(), `language:     "go"`, `language:     "dart"`, 1)
	cfg = strings.Replace(cfg, "build: {\n\tlanguage:     \"dart\"", "build: {\n\tlanguage:     \"dart\"\n\tmode:         \"library\"\n\tpackages: [\n\t\t\"./...\",\n\t]\n\trunTests:     true", 1)
	cfg = withoutReleaseArtifacts(cfg)
	_ = setupTempWorkdirWithConfig(t, cfg)
	oldDartBuildPackages := dartBuildPackages
	t.Cleanup(func() { dartBuildPackages = oldDartBuildPackages })
	dartBuildPackages = func(runTests bool) error {
		if !runTests {
			t.Fatalf("expected runTests=true")
		}
		return nil
	}
	stubReleaseFlow(t, "1.2.3", false)
	var capturedTag string
	var capturedArtifacts []string
	createRelease = func(tag string, artifacts []string, notesMode string, notesFile string, draft bool) error {
		capturedTag = tag
		capturedArtifacts = append([]string{}, artifacts...)
		return nil
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"release", "--draft"}, &out, &errOut)
	if result.ExitCode != ExitOK {
		t.Fatalf("expected success, got %d stderr=%s", result.ExitCode, errOut.String())
	}
	if capturedTag != "v1.2.3" {
		t.Fatalf("unexpected tag: %s", capturedTag)
	}
	if len(capturedArtifacts) != 0 {
		t.Fatalf("expected no artifacts for dart library release, got: %v", capturedArtifacts)
	}
}

func TestRunReleaseSupportsNoSuffixModeWithMultipleTargets(t *testing.T) {
	cfg := noSuffixBuildConfig()
	_ = setupTempWorkdirWithConfig(t, cfg)
	stubBuildArtifacts(t)
	var capturedArtifacts []string
	stubReleaseCaptureArtifacts(t, "1.2.3", false, &capturedArtifacts)
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"release"}, &out, &errOut)
	if result.ExitCode != ExitOK {
		t.Fatalf("expected release success, got %d (%s)", result.ExitCode, errOut.String())
	}
	if len(capturedArtifacts) == 0 {
		t.Fatalf("expected captured artifacts")
	}
}

func TestRunReleaseLibraryModeWithoutArtifacts(t *testing.T) {
	cfg := strings.Replace(testConfigCue(), goBinaryBuildFixture, `build: {
	language: "go"
	mode:     "library"
	packages: ["./..."]
}`, 1)
	cfg = withoutReleaseArtifacts(cfg)
	_ = setupTempWorkdirWithConfig(t, cfg)
	oldGoBuildPackages := goBuildPackages
	t.Cleanup(func() { goBuildPackages = oldGoBuildPackages })
	goBuildPackages = func(goos string, goarch string, packages []string, runTests bool, _ config.CGOConfig) error {
		return nil
	}
	var capturedArtifacts []string
	stubReleaseCaptureArtifacts(t, "1.2.3", false, &capturedArtifacts)
	var out bytes.Buffer
	var errOut bytes.Buffer
	result := Run([]string{"release"}, &out, &errOut)
	if result.ExitCode != ExitOK {
		t.Fatalf("expected release success, got %d (%s)", result.ExitCode, errOut.String())
	}
	if len(capturedArtifacts) != 0 {
		t.Fatalf("expected no artifacts, got %v", capturedArtifacts)
	}
}
