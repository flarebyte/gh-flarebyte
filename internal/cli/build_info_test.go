// purpose: Verify build metadata hydration and version source parsing.
package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/flarebyte/gh-flarebyte/internal/buildinfo"
	"github.com/flarebyte/gh-flarebyte/internal/config"
)

func setupHydrateBuildInfoTestEnv(
	t *testing.T,
	resolveFn func(sourcePath string) (string, error),
	gitFn func(args ...string) (string, error),
	nowFn func() time.Time,
	goVersionFn func() string,
) {
	t.Helper()
	oldResolveBuildVersion := resolveBuildVersion
	oldReadGitOutput := readGitOutput
	oldCurrentTimeUTC := currentTimeUTC
	oldCurrentGoVersion := currentGoVersion
	oldVersion := buildinfo.Version
	oldCommitID := buildinfo.CommitID
	oldDate := buildinfo.Date
	oldGoVersion := buildinfo.GoVersion
	t.Cleanup(func() {
		resolveBuildVersion = oldResolveBuildVersion
		readGitOutput = oldReadGitOutput
		currentTimeUTC = oldCurrentTimeUTC
		currentGoVersion = oldCurrentGoVersion
		buildinfo.Version = oldVersion
		buildinfo.CommitID = oldCommitID
		buildinfo.Date = oldDate
		buildinfo.GoVersion = oldGoVersion
	})
	resolveBuildVersion = resolveFn
	readGitOutput = gitFn
	currentTimeUTC = nowFn
	currentGoVersion = goVersionFn
}

func TestHydrateBuildInfoPopulatesAllFields(t *testing.T) {
	setupHydrateBuildInfoTestEnv(
		t,
		func(sourcePath string) (string, error) { return "1.2.3", nil },
		func(args ...string) (string, error) { return "abc123def456", nil },
		func() time.Time { return time.Date(2026, 5, 2, 12, 34, 56, 0, time.UTC) },
		func() string { return "go1.24.1" },
	)

	hydrateBuildInfo(config.ReleaseConfigRaw{VersionSource: "main.project.yaml"})

	if buildinfo.Version != "1.2.3" {
		t.Fatalf("unexpected version: %s", buildinfo.Version)
	}
	if buildinfo.CommitID != "abc123def456" {
		t.Fatalf("unexpected commit id: %s", buildinfo.CommitID)
	}
	if buildinfo.Date != "2026-05-02T12:34:56Z" {
		t.Fatalf("unexpected date: %s", buildinfo.Date)
	}
	if buildinfo.GoVersion != "go1.24.1" {
		t.Fatalf("unexpected go version: %s", buildinfo.GoVersion)
	}
}

func TestHydrateBuildInfoKeepsExistingWhenVersionAndGitUnavailable(t *testing.T) {
	setupHydrateBuildInfoTestEnv(
		t,
		func(sourcePath string) (string, error) { return "", os.ErrNotExist },
		func(args ...string) (string, error) { return "", os.ErrNotExist },
		func() time.Time { return time.Date(2026, 5, 2, 1, 2, 3, 0, time.UTC) },
		func() string { return "go1.24.2" },
	)
	buildinfo.Version = "dev"
	buildinfo.CommitID = "unknown"

	hydrateBuildInfo(config.ReleaseConfigRaw{VersionSource: "main.project.yaml"})

	if buildinfo.Version != "dev" {
		t.Fatalf("expected existing version to remain, got: %s", buildinfo.Version)
	}
	if buildinfo.CommitID != "unknown" {
		t.Fatalf("expected existing commit to remain, got: %s", buildinfo.CommitID)
	}
	if buildinfo.Date != "2026-05-02T01:02:03Z" {
		t.Fatalf("unexpected date: %s", buildinfo.Date)
	}
	if buildinfo.GoVersion != "go1.24.2" {
		t.Fatalf("unexpected go version: %s", buildinfo.GoVersion)
	}
}

func TestHydrateBuildInfoUsesLiteralVersion(t *testing.T) {
	setupHydrateBuildInfoTestEnv(
		t,
		func(sourcePath string) (string, error) {
			t.Fatalf("unexpected version source read: %q", sourcePath)
			return "", nil
		},
		func(args ...string) (string, error) { return "", os.ErrNotExist },
		time.Now,
		func() string { return "go1.24.1" },
	)

	hydrateBuildInfo(config.ReleaseConfigRaw{Version: "1.2.3-rc.1"})
	if buildinfo.Version != "1.2.3-rc.1" {
		t.Fatalf("unexpected version: %s", buildinfo.Version)
	}
}

func TestResolveVersionFromSourceYAMLAndJSON(t *testing.T) {
	tmpDir := t.TempDir()
	yamlPath := filepath.Join(tmpDir, "v.yaml")
	_ = os.WriteFile(yamlPath, []byte("version: 1.2.3\n"), 0o644)
	jsonPath := filepath.Join(tmpDir, "v.json")
	_ = os.WriteFile(jsonPath, []byte(`{"version":"1.2.3-rc.1"}`), 0o644)
	v1, err := resolveVersionFromSource(yamlPath)
	if err != nil || v1 != "1.2.3" {
		t.Fatalf("expected yaml version")
	}
	v2, err := resolveVersionFromSource(jsonPath)
	if err != nil || v2 != "1.2.3-rc.1" {
		t.Fatalf("expected json version")
	}
}
