// purpose: Verify Cargo build modes, artifact staging, and release checks.
package cli

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/flarebyte/gh-flarebyte/internal/config"
	"path/filepath"
)

func TestRustBuildModes(t *testing.T) {
	for _, mode := range []string{"library", "binary", "package"} {
		t.Run(mode, func(t *testing.T) {
			project := setupRust(t, mode)
			stubRust(t, project)
			var out, errOut bytes.Buffer
			res := Run([]string{"build", "--output-dir", "output with spaces"}, &out, &errOut)
			if res.ExitCode != ExitOK {
				t.Fatalf("%+v %s", res, &errOut)
			}
			if mode == "library" {
				if _, err := os.Stat("output with spaces"); !os.IsNotExist(err) {
					t.Fatal("library build produced assets")
				}
				return
			}
			data, err := os.ReadFile("output with spaces/checksums.txt")
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				parts := strings.SplitN(line, "  ", 2)
				if len(parts) != 2 {
					t.Fatalf("invalid checksum: %s", line)
				}
				sum, err := sha256File(filepath.Join("output with spaces", parts[1]))
				if err != nil || sum != parts[0] {
					t.Fatalf("incorrect checksum: %s %v", line, err)
				}
			}
		})
	}
}

func TestRustReleaseFreshAssets(t *testing.T) {
	for _, mode := range []string{"library", "binary", "package"} {
		t.Run(mode, func(t *testing.T) {
			project := setupRust(t, mode)
			stubRust(t, project)
			if err := os.MkdirAll("build", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile("build/stale.crate", []byte("stale"), 0o644); err != nil {
				t.Fatal(err)
			}
			oldTag, oldCreate := tagExists, createRelease
			t.Cleanup(func() { tagExists, createRelease = oldTag, oldCreate })
			tagExists = func(string) (bool, error) { return false, nil }
			var uploaded []string
			createRelease = func(tag string, assets []string, notesMode, notesFile string, draft bool) error {
				if tag != "v1.2.3" || !draft {
					t.Fatalf("tag=%s draft=%v", tag, draft)
				}
				uploaded = assets
				return nil
			}
			var out, errOut bytes.Buffer
			res := Run([]string{"release", "--draft"}, &out, &errOut)
			if res.ExitCode != ExitOK {
				t.Fatalf("%+v %s", res, &errOut)
			}
			if mode == "library" && len(uploaded) != 0 {
				t.Fatal("library uploaded assets")
			}
			if mode != "library" && len(uploaded) < 2 {
				t.Fatalf("missing artifacts: %v", uploaded)
			}
			for _, path := range uploaded {
				if strings.Contains(path, "stale") {
					t.Fatal("uploaded stale artifact")
				}
			}
		})
	}
}

func TestRustMultiTargetStaging(t *testing.T) {
	project := setupRust(t, "binary")
	stubRust(t, project)
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Build.Targets = []string{"linux-amd64", "windows-amd64"}
	cfg.Build.ArtifactTargetSuffix = false
	cfg.Build.ChecksumFile = "manifests/custom.sha256"
	built, err := buildRust(cfg, "", "", &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	for _, include := range []bool{true, false} {
		staged, err := stageFreshRelease(built, cfg.Build.OutputDir, "release assets", include)
		if err != nil {
			t.Fatal(err)
		}
		want := 4
		if include {
			want++
		}
		if len(staged) != want {
			t.Fatalf("assets=%v", staged)
		}
		for _, path := range staged {
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
		}
	}
	info, err := os.Stat("release assets/linux-amd64/gh-flarebyte-linux-amd64")
	if err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("executable permissions: %v %v", info, err)
	}
	data, err := os.ReadFile("release assets/custom.sha256")
	if err != nil || !strings.Contains(string(data), "windows-amd64/gh-flarebyte-windows-amd64.zip") {
		t.Fatalf("manifest=%s err=%v", data, err)
	}
}

func TestRustBuildStopsOnTestFailure(t *testing.T) {
	project := setupRust(t, "package")
	calls := stubRust(t, project)
	delegate := runCommandCapture
	runCommandCapture = func(name string, args, env []string) (string, string, error) {
		if name == "cargo" && args[0] == "test" {
			if !contains(args, "aarch64-apple-darwin") {
				t.Fatalf("tests did not select compiler host: %v", args)
			}
			return "test failed", "", fmt.Errorf("tests failed")
		}
		return delegate(name, args, env)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Build.RunTests = true
	if _, err := buildRust(cfg, "", "", &bytes.Buffer{}); err == nil {
		t.Fatal("ignored test failure")
	}
	for _, call := range *calls {
		if call[0] == "package" {
			t.Fatal("packaged after test failure")
		}
	}
}
