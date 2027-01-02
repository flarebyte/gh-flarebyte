package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/flarebyte/gh-flarebyte/internal/buildmetadata"
)

const testMetadataPath = "build_info_generated.go"

func metadataConfig() string {
	return strings.Replace(testConfigCue(), "build: {", `build: {
	mainPackage: "."
	versionInfo: { path: "build_info_generated.go" }`, 1)
}

func metadataProject(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("metadata generation requires an atomic replacement host")
	}
	diffFixture(t)
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	diffTestWrite(t, ".gh-flarebyte.cue", metadataConfig())
	diffTestWrite(t, "main.project.yaml", "version: 1.2.3\n")
	diffTestWrite(t, ".gitignore", "/"+testMetadataPath+"\n/build/\n")
	diffTestWrite(t, "go.mod", "module example.invalid/buildtest\n\ngo 1.24.1\n")
	diffTestWrite(t, "main.go", "package main\nimport \"fmt\"\nfunc main() { fmt.Println(generatedBuildInfo()) }\n")
	diffTestWrite(t, "fallback.go", "//go:build !flarebyte_build_info\n\npackage main\nfunc generatedBuildInfo() string { return \"dev\" }\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "configure metadata fixture")
	return diffTestGit(t, "rev-parse", "HEAD")
}

func runMetadataCommand(t *testing.T, code int, diagnostic string, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	result := Run(args, &stdout, &stderr)
	if result.ExitCode != code || !strings.Contains(stderr.String(), diagnostic) {
		t.Fatalf("Run %v = %d, want %d and %q; stdout=%s stderr=%s", args, result.ExitCode, code, diagnostic, &stdout, &stderr)
	}
	return stdout.String()
}

func TestMetadataBuildPublishesVerifiedArtifacts(t *testing.T) {
	metadataProject(t)
	target := runtime.GOOS + "-" + runtime.GOARCH
	configuration := strings.Replace(metadataConfig(), `"linux-amd64"`, `"`+target+`"`, 1)
	diffTestWrite(t, ".gh-flarebyte.cue", configuration)
	diffTestGit(t, "add", ".gh-flarebyte.cue")
	diffTestGit(t, "commit", "--amend", "--no-edit")
	commit := diffTestGit(t, "rev-parse", "HEAD")

	runMetadataCommand(t, ExitOK, "", "version", "generate", "--commit", commit)
	generated, err := os.ReadFile(testMetadataPath)
	if err != nil || !bytes.Contains(generated, []byte("2026-11-10T14:00:00Z")) {
		t.Fatalf("expected selected commit's timestamp: %v\n%s", err, generated)
	}
	output := filepath.Join("build", "with spaces")
	args := []string{"build", "--generate-version", "--commit", commit, "--target", target, "--output-dir", output}
	runMetadataCommand(t, ExitOK, "", args...)
	binary := filepath.Join(output, "gh-flarebyte-"+target)
	cmd := exec.Command(filepath.Join(".", binary), "--version")
	cmd.Env = []string{"PATH="}
	payload, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run built executable: %v\n%s", err, payload)
	}
	var record buildmetadata.Record
	if err := json.Unmarshal(payload, &record); err != nil {
		t.Fatal(err)
	}
	if record.Version != "1.2.3" || record.Commit != commit || record.Date != "2026-11-10T14:00:00Z" ||
		record.Target.OS == nil || *record.Target.OS != runtime.GOOS || record.Target.Arch == nil || *record.Target.Arch != runtime.GOARCH {
		t.Fatalf("incorrect compiled metadata: %s", payload)
	}
	if err := buildmetadata.VerifyGoBinary(binary, record); err != nil {
		t.Fatal(err)
	}
	wrong := record
	wrong.Commit = strings.Repeat("0", 40)
	if err := buildmetadata.VerifyGoBinary(binary, wrong); err == nil || !strings.Contains(err.Error(), "mismatched") {
		t.Fatalf("expected wrong commit to fail verification, got %v", err)
	}
	wrong = record
	wrong.Target = buildmetadata.NativeTarget(runtime.GOOS, "wrong")
	if err := buildmetadata.VerifyGoBinary(binary, wrong); err == nil || !strings.Contains(err.Error(), "executable target") {
		t.Fatalf("expected wrong target to fail verification, got %v", err)
	}
	manifestPath := filepath.Join(output, "checksums.txt")
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, filename := range []string{filepath.Base(binary), filepath.Base(binary) + ".tar.gz"} {
		digest, err := sha256File(filepath.Join(output, filename))
		if err != nil || !bytes.Contains(manifest, []byte(digest+"  "+filename+"\n")) {
			t.Fatalf("incorrect checksum for %q: %v\n%s", filename, err, manifest)
		}
	}
	after, err := os.ReadFile(testMetadataPath)
	if err != nil || !bytes.Equal(after, generated) {
		t.Fatalf("standalone file changed: %v", err)
	}
	if state := diffTestGit(t, "status", "--porcelain"); state != "" {
		t.Fatalf("build changed the checkout: %s", state)
	}
	t.Setenv("GOFLAGS", "'-overlay=missing.json'")
	runMetadataCommand(t, ExitBuildFailure, "quoted GOFLAGS", args...)
	after, err = os.ReadFile(manifestPath)
	if err != nil || !bytes.Equal(after, manifest) {
		t.Fatalf("failed build changed existing checksums: %v", err)
	}
}

func TestMetadataCommandRejectsInvalidInputs(t *testing.T) {
	commit := metadataProject(t)
	for _, tc := range []struct {
		name       string
		args       []string
		diagnostic string
	}{
		{"missing commit", []string{"version", "generate"}, "exactly one"},
		{"both commit sources", []string{"version", "generate", "--commit", commit, "--github-actions"}, "exactly one"},
		{"outside actions", []string{"build", "--generate-version", "--github-actions"}, "requires a GitHub Actions checkout"},
		{"invalid id", []string{"version", "generate", "--commit", "HEAD"}, "full lowercase Git commit"},
		{"invalid date", []string{"version", "generate", "--commit", commit, "--date", "2026-02-30T00:00:00Z"}, "UTC timestamp"},
		{"unknown generate target", []string{"version", "generate", "--commit", commit, "--target", "darwin-arm64"}, "select a configured build target"},
		{"unknown build target", []string{"build", "--generate-version", "--commit", commit, "--target", "darwin-arm64"}, "not present in build.targets"},
		{"build without opt-in", []string{"build", "--date", "2026-01-01T00:00:00Z"}, "require --generate-version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GITHUB_ACTIONS", "false")
			runMetadataCommand(t, ExitUsage, tc.diagnostic, tc.args...)
		})
	}
	runMetadataCommand(t, ExitFailure, "does not match checkout HEAD", "version", "generate", "--commit", strings.Repeat("a", 40))
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_SHA", commit)
	runMetadataCommand(t, ExitOK, "", "version", "generate", "--github-actions")
	if err := os.Remove(testMetadataPath); err != nil {
		t.Fatal(err)
	}
	diffTestWrite(t, "untracked.txt", "uncommitted\n")
	runMetadataCommand(t, ExitFailure, "without tracked changes or untracked files", "version", "generate", "--commit", commit)
	diffTestGit(t, "update-index", "--assume-unchanged", "main.go")
	runMetadataCommand(t, ExitFailure, "cannot verify hidden worktree changes", "version", "generate", "--commit", commit)
	if _, err := os.Lstat(testMetadataPath); !os.IsNotExist(err) {
		t.Fatalf("unexpected generated output: %v", err)
	}
}

func TestMetadataSourceExportAndUnsafeDestinations(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("metadata generation requires an atomic replacement host")
	}
	t.Chdir(t.TempDir())
	diffTestWrite(t, ".gh-flarebyte.cue", metadataConfig())
	diffTestWrite(t, "main.go", "package main\n")
	diffTestWrite(t, "release.data", "version: 1.2.3\n")
	if err := os.Symlink("release.data", "main.project.yaml"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	args := []string{"version", "generate", "--commit", strings.Repeat("a", 40), "--date", "2027-01-01T00:00:00Z"}
	runMetadataCommand(t, ExitOK, "", args...)
	runMetadataCommand(t, ExitOK, "", args...)
	runMetadataCommand(t, ExitOK, "", args[:4]...)
	diffTestWrite(t, testMetadataPath, "package main\n")
	runMetadataCommand(t, ExitFailure, "refusing to overwrite", args...)
	if data, err := os.ReadFile(testMetadataPath); err != nil || string(data) != "package main\n" {
		t.Fatalf("authored file changed: %v, %q", err, data)
	}
	if err := os.Remove(testMetadataPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("main.go", testMetadataPath); err != nil {
		t.Fatal(err)
	}
	runMetadataCommand(t, ExitFailure, "unsafe metadata destination", args...)
	diffTestWrite(t, ".gh-flarebyte.cue", strings.Replace(metadataConfig(), testMetadataPath, "../escape.go", 1))
	runMetadataCommand(t, ExitFailure, "repository-relative Go source file", args...)
	diffTestWrite(t, ".gh-flarebyte.cue", metadataConfig())
	diffTestWrite(t, "release.data", "version: 01.2.3\n")
	if err := os.Remove(testMetadataPath); err != nil {
		t.Fatal(err)
	}
	runMetadataCommand(t, ExitFailure, "semantic release version", args...)
	if _, err := os.Lstat(testMetadataPath); !os.IsNotExist(err) {
		t.Fatalf("invalid version created metadata: %v", err)
	}
}

func TestMetadataBuildGraphRejectsUnsafeInputs(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, graph, want string
	}{
		{"malformed", "{", "decode Go build graph"},
		{"empty", "", "exactly one main package"},
		{"outside main", `{"Name":"main","Dir":"/outside"}`, "main package inside"},
		{"external replacement", "", "outside the verified source snapshot"},
		{"without metadata file", "", "does not compile"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			graph := tc.graph
			switch tc.name {
			case "external replacement":
				payload, err := json.Marshal(map[string]any{"Name": "main", "Dir": root, "Module": map[string]any{"Replace": map[string]string{"Dir": filepath.Dir(root)}}})
				if err != nil {
					t.Fatal(err)
				}
				graph = string(payload)
			case "without metadata file":
				payload, err := json.Marshal(map[string]string{"Name": "main", "Dir": root})
				if err != nil {
					t.Fatal(err)
				}
				graph = string(payload)
			}
			if err := verifyGoBuildGraph(root, testMetadataPath, []byte(graph)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}

func TestMetadataSnapshotCopiesOnlySelectedFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture requires Unix symlinks")
	}
	source, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stage := t.TempDir()
	diffTestWrite(t, filepath.Join(source, "main.go"), "package main\n")
	diffTestWrite(t, filepath.Join(source, "ignored.go"), "this cannot enter a tracked snapshot")
	if err := os.Symlink("main.go", filepath.Join(source, "alias.go")); err != nil {
		t.Fatal(err)
	}
	generation := metadataGeneration{root: source, path: testMetadataPath, tracked: []string{"main.go", "alias.go"}}
	if err := snapshotBuildSource(generation, stage, filepath.Join(source, "build"), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(stage, "ignored.go")); !os.IsNotExist(err) {
		t.Fatalf("ignored input entered the snapshot: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(stage, "alias.go")); err != nil || string(data) != "package main\n" {
		t.Fatalf("internal alias did not survive copying: %v, %q", err, data)
	}
	if err := os.Symlink(stage, filepath.Join(source, "escape")); err != nil {
		t.Fatal(err)
	}
	generation.tracked = []string{"escape"}
	if err := snapshotBuildSource(generation, stage, filepath.Join(source, "build"), ""); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("external alias accepted: %v", err)
	}
	if err := os.Symlink(filepath.Join("..", filepath.Base(source), "main.go"), filepath.Join(source, "rebased")); err != nil {
		t.Fatal(err)
	}
	generation.tracked = []string{"rebased"}
	if err := snapshotBuildSource(generation, stage, filepath.Join(source, "build"), ""); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("relocated alias accepted: %v", err)
	}
	generation.tracked = nil
	if err := snapshotBuildSource(generation, stage, filepath.Join(source, "build"), ""); err == nil {
		t.Fatal("export snapshot accepted in-tree output")
	}
}
