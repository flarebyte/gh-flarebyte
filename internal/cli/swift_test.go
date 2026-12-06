// purpose: Verify SwiftPM developer commands, dependency checks, and toolchain configuration.
package cli

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"encoding/json"
	"github.com/flarebyte/gh-flarebyte/internal/config"
	"path/filepath"
)

const swiftXCTest = "Test Case 'MathTests.testAdds' passed (0.001 seconds).\nTest Case 'MathTests.testSkipped' skipped (0.001 seconds).\nExecuted 2 tests, with 1 test skipped and 0 failures (0 unexpected) in 0.002 seconds\n"
const swiftEvents = `{"version":0,"kind":"test","payload":{"kind":"function","name":"modernAdds()","id":"Module.modernAdds()"}}
{"version":0,"kind":"test","payload":{"kind":"function","name":"modernSkipped()","id":"Module.modernSkipped()"}}
{"version":0,"kind":"event","payload":{"kind":"runStarted"}}
{"version":0,"kind":"event","payload":{"kind":"testStarted","testID":"Module.modernAdds()"}}
{"version":0,"kind":"event","payload":{"kind":"testEnded","testID":"Module.modernAdds()"}}
{"version":0,"kind":"event","payload":{"kind":"testSkipped","testID":"Module.modernSkipped()"}}
{"version":0,"kind":"event","payload":{"kind":"runEnded"}}
`

func swiftConfigCue(mode string) string {
	s := strings.Replace(rustConfigCue(mode), `language: "rust"`, `language: "swift"`, 1)
	s = strings.Replace(s, "Cargo.toml", "main.project.yaml", 1)
	s = strings.Replace(s, "linux-amd64", "darwin-arm64", 1)
	return s
}

func setupSwift(t *testing.T, mode string) swiftProject {
	t.Helper()
	root := setupTempWorkdirWithConfig(t, swiftConfigCue(mode))
	for name, body := range map[string]string{"Package.swift": "// swift-tools-version: 6.0\n", "main.project.yaml": "version: 1.2.3\n", "Sources/Math/Math.swift": "public func add() {}\n", "Tests/MathTests/Tests.swift": "import Testing\n"} {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return swiftProject{Path: root, Targets: []swiftTarget{{Name: "Math", Type: "library", Path: "Sources/Math", Sources: []string{"Math.swift"}}, {Name: "MathTests", Type: "test", Path: "Tests/MathTests", Sources: []string{"Tests.swift"}}}, Products: []swiftProduct{{Name: "demo", Type: map[string]json.RawMessage{"executable": json.RawMessage("null")}}}}
}

func stubSwift(t *testing.T, project swiftProject) *[][]string {
	t.Helper()
	old := runCommandCapture
	t.Cleanup(func() { runCommandCapture = old })
	var calls [][]string
	runCommandCapture = func(name string, args, env []string) (string, string, error) {
		if name != "swift" {
			t.Fatalf("unexpected tool %s", name)
		}
		calls = append(calls, append([]string(nil), args...))
		flag := func(key string) string {
			for i, arg := range args {
				if arg == key && i+1 < len(args) {
					return args[i+1]
				}
			}
			return ""
		}
		switch args[0] {
		case "--version":
			return "Apple Swift version 6.0.3", "", nil
		case "-print-target-info":
			return `{"target":{"triple":"arm64-apple-macosx14.0"}}`, "", nil
		case "package":
			if contains(args, "dump-package") {
				return `{"dependencies":[],"toolsVersion":{"_version":"6.0.0"}}`, "", nil
			}
			data, err := json.Marshal(project)
			return string(data), "", err
		case "test":
			if path := flag("--event-stream-output-path"); path != "" {
				if err := os.WriteFile(path, []byte(swiftEvents), 0o644); err != nil {
					return "", "", err
				}
			}
			if contains(args, "--enable-code-coverage") {
				path := filepath.Join(flag("--scratch-path"), "coverage.json")
				body := fmt.Sprintf(`{"type":"llvm.coverage.json.export","data":[{"files":[{"filename":%q,"summary":{"lines":{"count":10,"covered":7}}}]}]}`, filepath.Join(project.Path, "Sources/Math/Math.swift"))
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					return "", "", err
				}
				if contains(args, "--show-codecov-path") {
					return path + "\n", "", nil
				}
			}
			return swiftXCTest, "", nil
		case "build":
			if contains(args, "--configuration") {
				dir := flag("--scratch-path")
				if err := os.WriteFile(filepath.Join(dir, "demo"), []byte("fresh executable"), 0o755); err != nil {
					return "", "", err
				}
				if contains(args, "--show-bin-path") {
					return dir + "\n", "", nil
				}
			}
		}
		return "", "", nil
	}
	return &calls
}

func TestSwiftDeveloperCommands(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"format"}, "FORMAT PASS"}, {[]string{"lint"}, "LINT PASS"},
		{[]string{"test", "--style", "per_test"}, "✓ Module.modernAdds()"},
		{[]string{"test", "--failed-only"}, ""}, {[]string{"cov", "--min", "0"}, "total=70.00%"},
	} {
		t.Run(tc.args[0]+tc.want, func(t *testing.T) {
			project := setupSwift(t, "library")
			calls := stubSwift(t, project)
			var out, diag bytes.Buffer
			result := Run(tc.args, &out, &diag)
			if result.ExitCode != 0 || !strings.Contains(out.String(), tc.want) {
				t.Fatalf("result=%+v out=%s err=%s", result, out.String(), diag.String())
			}
			if tc.want == "" && out.Len() != 0 {
				t.Fatal(out.String())
			}
			for _, args := range *calls {
				if (args[0] == "test" || args[0] == "build" || contains(args, "describe")) && !contains(args, "--force-resolved-versions") {
					t.Fatalf("unlocked %v", args)
				}
			}
		})
	}
}

func TestSwiftDependencyAndToolFailures(t *testing.T) {
	project := setupSwift(t, "library")
	stubSwift(t, project)
	original := runCommandCapture
	runCommandCapture = func(name string, args, env []string) (string, string, error) {
		if contains(args, "dump-package") {
			return `{"dependencies":[{"sourceControl":[]}],"toolsVersion":{"_version":"6.0.0"}}`, "", nil
		}
		return original(name, args, env)
	}
	if _, err := loadSwiftProject(os.Environ()); err == nil || !strings.Contains(err.Error(), "Package.resolved") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat("Package.resolved"); !os.IsNotExist(err) {
		t.Fatal("lock created")
	}
	runCommandCapture = func(name string, args, env []string) (string, string, error) {
		return "", "missing Swift", fmt.Errorf("tool unavailable")
	}
	for _, args := range [][]string{{"test"}, {"format"}, {"lint"}, {"cov"}, {"build"}} {
		var out, diag bytes.Buffer
		result := Run(args, &out, &diag)
		if result.ExitCode == 0 || !strings.Contains(diag.String(), "missing Swift") {
			t.Fatalf("%+v %s", result, diag.String())
		}
	}
}

func TestSwiftLocalDependencyLockPreflight(t *testing.T) {
	for _, tc := range []struct {
		name, childManifest, wantError string
	}{
		{"local only", `{"dependencies":[]}`, ""},
		{"transitive remote", `{"dependencies":[{"sourceControl":[]}]}`, "Package.resolved"},
		{"local cycle", `{"dependencies":[{"fileSystem":[{"path":".."}]}]}`, ""},
		{"malformed local", `{"dependencies":[{"fileSystem":[{}]}]}`, "missing Swift local dependency path"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := setupSwift(t, "library")
			if err := os.Mkdir("Bridge", 0o755); err != nil {
				t.Fatal(err)
			}
			bridgePath, err := filepath.EvalSymlinks(filepath.Join(project.Path, "Bridge"))
			if err != nil {
				t.Fatal(err)
			}
			stubSwift(t, project)
			original := runCommandCapture
			dumps, describes := 0, 0
			runCommandCapture = func(name string, args, env []string) (string, string, error) {
				if contains(args, "dump-package") {
					dumps++
					if dumps > 2 {
						t.Fatal("local dependency traversal did not stop at a visited package")
					}
					if contains(args, "--package-path") {
						if args[len(args)-1] != bridgePath {
							t.Fatalf("unexpected local manifest path: %v", args)
						}
						return tc.childManifest, "", nil
					}
					return `{"dependencies":[{"fileSystem":[{"path":"Bridge"}]}]}`, "", nil
				}
				if contains(args, "describe") {
					describes++
				}
				return original(name, args, env)
			}
			_, err = loadSwiftProject(os.Environ())
			if tc.wantError == "" {
				if err != nil || describes != 1 {
					t.Fatalf("local project rejected: %v (describe calls %d)", err, describes)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) || describes != 0 {
				t.Fatalf("expected preflight error %q, got %v (describe calls %d)", tc.wantError, err, describes)
			}
			if _, err := os.Stat("Package.resolved"); !os.IsNotExist(err) {
				t.Fatal("preflight created a lockfile")
			}
		})
	}
}

func TestSwiftMinimumToolchainAndManifest(t *testing.T) {
	project := setupSwift(t, "library")
	stubSwift(t, project)
	original := runCommandCapture
	runCommandCapture = func(name string, args, env []string) (string, string, error) {
		if args[0] == "--version" {
			return "Apple Swift version 5.9.2", "", nil
		}
		return original(name, args, env)
	}
	if _, err := loadSwiftProject(os.Environ()); err == nil || !strings.Contains(err.Error(), "Swift 6+") {
		t.Fatalf("%v", err)
	}
	runCommandCapture = original
	if err := os.Remove("Package.swift"); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSwiftProject(os.Environ()); err == nil || !strings.Contains(err.Error(), "Package.swift") {
		t.Fatalf("%v", err)
	}
}

func TestSwiftConfigModesAndDefaults(t *testing.T) {
	setupSwift(t, "binary")
	cfg, err := config.Load(".gh-flarebyte.cue")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Build.MainPackage != "" {
		t.Fatalf("default Swift product should be inferred: %s", cfg.Build.MainPackage)
	}
	if cfg.Build.Mode != "binary" || cfg.Build.Language != "swift" {
		t.Fatalf("%+v", cfg.Build)
	}
	if err := os.WriteFile(".gh-flarebyte.cue", []byte(swiftConfigCue("package")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(".gh-flarebyte.cue"); err == nil {
		t.Fatal("Swift package mode accepted")
	}
}
