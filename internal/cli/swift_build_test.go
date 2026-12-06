// purpose: Verify SwiftPM build selection, artifacts, and release checks.
package cli

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"encoding/json"
	"path/filepath"
)

func TestSwiftBuildAndFreshRelease(t *testing.T) {
	for _, mode := range []string{"library", "binary"} {
		t.Run(mode, func(t *testing.T) {
			project := setupSwift(t, mode)
			stubSwift(t, project)
			var out, diag bytes.Buffer
			result := Run([]string{"build", "--output-dir", "output with spaces"}, &out, &diag)
			if result.ExitCode != 0 {
				t.Fatalf("%+v %s", result, diag.String())
			}
			if mode == "binary" {
				checksums, err := os.ReadFile("output with spaces/checksums.txt")
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(checksums), "gh-flarebyte-darwin-arm64.tar.gz") {
					t.Fatal(string(checksums))
				}
				entries := strings.Split(strings.TrimSpace(string(checksums)), "\n")
				if len(entries) != 2 {
					t.Fatalf("expected archive and executable checksums: %s", checksums)
				}
				for _, entry := range entries {
					parts := strings.SplitN(entry, "  ", 2)
					if len(parts) != 2 {
						t.Fatalf("invalid checksum entry: %s", entry)
					}
					sum, err := sha256File(filepath.Join("output with spaces", parts[1]))
					if err != nil || sum != parts[0] {
						t.Fatalf("incorrect checksum: %s (%v)", entry, err)
					}
				}
				if err := os.MkdirAll("build", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile("build/stale.tar.gz", []byte("stale"), 0o644); err != nil {
					t.Fatal(err)
				}
			} else if _, err := os.Stat("output with spaces"); !os.IsNotExist(err) {
				t.Fatalf("library verification produced artifacts: %v", err)
			}
			t.Setenv("GH_FLAREBYTE_FAKE_RELEASE", "1")
			out.Reset()
			diag.Reset()
			result = Run([]string{"release", "--draft"}, &out, &diag)
			if result.ExitCode != 0 || strings.Contains(out.String(), "stale.tar.gz") {
				t.Fatalf("%+v %s %s", result, out.String(), diag.String())
			}
		})
	}
}

func TestSwiftSelectionAndTargets(t *testing.T) {
	project := setupSwift(t, "library")
	stubSwift(t, project)
	if product, err := swiftExecutable(project, ""); err != nil || product != "demo" {
		t.Fatalf("%s %v", product, err)
	}
	project.Products = append(project.Products, swiftProduct{Name: "other", Type: map[string]json.RawMessage{"executable": json.RawMessage("null")}})
	if _, err := swiftExecutable(project, ""); err == nil {
		t.Fatal("ambiguous product accepted")
	}
	if _, err := swiftExecutable(project, "other"); err != nil {
		t.Fatal(err)
	}
	for _, selection := range [][]string{{"missing"}, {"MathTests"}, {"./...", "Math"}} {
		if _, err := swiftSelectedTargets(project, selection); err == nil {
			t.Fatal(selection)
		}
	}
	if selected, err := swiftSelectedTargets(project, []string{"Math"}); err != nil || len(selected) != 1 {
		t.Fatalf("%v %v", selected, err)
	}
	var out, diag bytes.Buffer
	if result := Run([]string{"build", "--target", "linux-amd64"}, &out, &diag); result.ExitCode != ExitUsage {
		t.Fatalf("%+v %s", result, diag.String())
	}
	if result := Run([]string{"build", "--target", "darwin-arm64"}, &out, &diag); result.ExitCode != 0 {
		t.Fatalf("%+v %s", result, diag.String())
	}
}

func TestSwiftInvalidTargetDoesNotRequireToolchain(t *testing.T) {
	for _, mode := range []string{"library", "binary"} {
		for _, target := range []string{"invalid", "windows-amd64", "linux-amd64"} {
			if mode == "library" && target == "linux-amd64" {
				continue // A valid native target needs toolchain host detection.
			}
			t.Run(mode+"/"+target, func(t *testing.T) {
				project := setupSwift(t, mode)
				stubSwift(t, project)
				runCommandCapture = func(string, []string, []string) (string, string, error) {
					t.Fatal("invalid target reached the Swift toolchain")
					return "", "", nil
				}
				var out, diag bytes.Buffer
				result := Run([]string{"build", "--target", target}, &out, &diag)
				if result.ExitCode != ExitUsage || !strings.Contains(diag.String(), target) || out.Len() != 0 {
					t.Fatalf("result=%+v stdout=%s stderr=%s", result, &out, &diag)
				}
			})
		}
	}
}

func TestSwiftBuildStopsBeforePackaging(t *testing.T) {
	project := setupSwift(t, "binary")
	calls := stubSwift(t, project)
	original := runCommandCapture
	if err := os.WriteFile(".gh-flarebyte.cue", []byte(strings.Replace(swiftConfigCue("binary"), "language:", "runTests: true\n language:", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	runCommandCapture = func(name string, args, env []string) (string, string, error) {
		if args[0] == "test" {
			return "assertion failed", "fixture build tests failed", fmt.Errorf("tests failed")
		}
		return original(name, args, env)
	}
	var out, diag bytes.Buffer
	result := Run([]string{"build"}, &out, &diag)
	if result.ExitCode != ExitBuildFailure || !strings.Contains(diag.String(), "fixture build tests failed") {
		t.Fatalf("%+v %s", result, diag.String())
	}
	for _, args := range *calls {
		if args[0] == "build" {
			t.Fatalf("build ran after failing tests: %v", args)
		}
	}
}

func TestSwiftRejectsIncompleteBinaryAssets(t *testing.T) {
	project := setupSwift(t, "binary")
	stubSwift(t, project)
	original := runCommandCapture
	runCommandCapture = func(name string, args, env []string) (string, string, error) {
		out, diag, err := original(name, args, env)
		if contains(args, "--show-bin-path") && err == nil {
			err = os.Mkdir(filepath.Join(strings.TrimSpace(out), "FixtureResources.bundle"), 0o755)
		}
		return out, diag, err
	}
	var out, diag bytes.Buffer
	result := Run([]string{"build"}, &out, &diag)
	if result.ExitCode != ExitBuildFailure || !strings.Contains(diag.String(), "resource bundles") {
		t.Fatalf("%+v %s", result, diag.String())
	}
	if _, err := os.Stat("build/checksums.txt"); !os.IsNotExist(err) {
		t.Fatalf("packaged incomplete binary: %v", err)
	}
}

func TestSwiftHostTargetMapping(t *testing.T) {
	original := runCommandCapture
	t.Cleanup(func() { runCommandCapture = original })
	for _, tc := range []struct{ triple, target string }{
		{"arm64-apple-macosx14.0", "darwin-arm64"}, {"x86_64-apple-macosx14.0", "darwin-amd64"},
		{"aarch64-unknown-linux-gnu", "linux-arm64"}, {"x86_64-unknown-linux-gnu", "linux-amd64"},
		{"arm64-apple-ios18.0", ""}, {"x86_64-unknown-windows-msvc", ""}, {"x86_64-unknown-linux-musl", ""},
	} {
		t.Run(tc.triple, func(t *testing.T) {
			runCommandCapture = func(name string, args, env []string) (string, string, error) {
				return fmt.Sprintf(`{"target":{"triple":%q}}`, tc.triple), "", nil
			}
			target, err := swiftHostTarget(nil)
			if tc.target == "" {
				if err == nil {
					t.Fatalf("accepted %s", tc.triple)
				}
			} else if err != nil || target != tc.target {
				t.Fatalf("%s %v", target, err)
			}
		})
	}
}
