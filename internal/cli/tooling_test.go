package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func setupTooling(t *testing.T, extra string) string {
	t.Helper()
	base, _, _ := strings.Cut(rustConfigCue("library"), "\ndevOutput:")
	root := setupTempWorkdirWithConfig(t, base+"\n"+extra+"\n")
	for _, dir := range []string{"e2e", "script", "checks"} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestToolingExecution(t *testing.T) {
	for _, runtime := range []string{"bun", "python3"} {
		for _, isolated := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", runtime, isolated), func(t *testing.T) {
				manager := "npm"
				if runtime == "python3" {
					manager = "uv"
				}
				deps := "."
				if isolated {
					deps = "checks"
				}
				root := setupTooling(t, fmt.Sprintf(`e2e: {runtime: %q, root: "checks", dependencies: {manager: %q, root: %q}}`, runtime, manager, deps))
				files := []string{"package.json", "package-lock.json"}
				if manager == "uv" {
					files = []string{"pyproject.toml", "uv.lock"}
				}
				for _, file := range files {
					if err := os.WriteFile(filepath.Join(deps, file), []byte("locked"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				old := runToolingCapture
				t.Cleanup(func() { runToolingCapture = old })
				calls := 0
				runToolingCapture = func(name string, args, env []string, dir string) (string, string, error) {
					calls++
					if calls == 1 {
						if name != manager || dir != filepath.Join(root, deps) {
							t.Fatalf("wrong install: %s %v in %s", name, args, dir)
						}
						return "", "", nil
					}
					if dir != root {
						t.Fatalf("execution cwd %s", dir)
					}
					if runtime == "bun" {
						if name != "bun" || !contains(args, "./checks") || !contains(args, "--no-install") {
							t.Fatalf("unexpected Bun invocation %s %v", name, args)
						}
						for _, arg := range args {
							if strings.HasPrefix(arg, "--reporter-outfile=") {
								if err := os.WriteFile(strings.TrimPrefix(arg, "--reporter-outfile="), []byte(typescriptJUnitFixture), 0o600); err != nil {
									t.Fatal(err)
								}
							}
						}
					} else {
						if name != "uv" || !contains(args, "--no-sync") || !contains(args, filepath.Join(root, "checks")) {
							t.Fatalf("unexpected Python invocation %s %v", name, args)
						}
						report := `[{"test":"passing","action":"pass"},{"test":"skipped","action":"skip"}]`
						if err := os.WriteFile(args[len(args)-1], []byte(report), 0o600); err != nil {
							t.Fatal(err)
						}
					}
					return "native stdout\n", "native stderr\n", nil
				}
				var out, diagnostics bytes.Buffer
				result := Run([]string{"e2e"}, &out, &diagnostics)
				if result.ExitCode != 0 || calls != 2 || !strings.Contains(out.String(), "tests=2 failed=0 skipped=1") ||
					strings.Contains(out.String(), "native stdout") || diagnostics.Len() != 0 {
					t.Fatalf("%+v calls=%d stdout=%q stderr=%q", result, calls, &out, &diagnostics)
				}
			})
		}
	}
}

func TestScriptArgumentsAndFailure(t *testing.T) {
	setupTooling(t, `script: {runtime: "python3"}`)
	if err := os.WriteFile("script/example.py", []byte("pass"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := runToolingCapture
	t.Cleanup(func() { runToolingCapture = old })
	runToolingCapture = func(name string, args, env []string, dir string) (string, string, error) {
		if name != "python3" || len(args) != 3 || args[1] != "--flag" || args[2] != "literal $(value)" {
			t.Fatalf("arguments changed: %s %v", name, args)
		}
		return "", "deliberate failure", fmt.Errorf("failed")
	}
	var out, diagnostics bytes.Buffer
	result := Run([]string{"script", "example.py", "--", "--flag", "literal $(value)"}, &out, &diagnostics)
	if result.ExitCode == 0 || !strings.Contains(diagnostics.String(), "deliberate failure") {
		t.Fatalf("%+v %s", result, &diagnostics)
	}
}

func TestToolingRejectsInvalidPathsAndReports(t *testing.T) {
	for _, mode := range []string{"missing config", "escape", "symlink", "wrong extension", "zero tests", "missing report"} {
		t.Run(mode, func(t *testing.T) {
			extra := `script: {runtime: "bun"}`
			if mode == "missing config" {
				extra = ""
			}
			if mode == "zero tests" || mode == "missing report" {
				extra = `e2e: {runtime: "bun"}`
			}
			setupTooling(t, extra)
			old := runToolingCapture
			t.Cleanup(func() { runToolingCapture = old })
			called := false
			runToolingCapture = func(name string, args, env []string, dir string) (string, string, error) {
				called = true
				if mode != "zero tests" && mode != "missing report" {
					t.Fatal("invalid path executed")
				}
				if mode == "zero tests" {
					for _, arg := range args {
						if strings.HasPrefix(arg, "--reporter-outfile=") {
							if err := os.WriteFile(strings.TrimPrefix(arg, "--reporter-outfile="), []byte(`<testsuite tests="0" failures="0" skipped="0"/>`), 0o600); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
				return "", "", nil
			}
			file := "bad.py"
			if mode == "escape" {
				file = "../outside.ts"
			}
			if mode == "symlink" {
				file = "linked.ts"
				outside := filepath.Join(t.TempDir(), "outside.ts")
				if err := os.WriteFile(outside, []byte(""), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, "script/linked.ts"); err != nil {
					t.Fatal(err)
				}
			}
			args := []string{"script", file}
			if mode == "zero tests" || mode == "missing report" {
				args = []string{"e2e"}
			}
			var out, diagnostics bytes.Buffer
			result := Run(args, &out, &diagnostics)
			if result.ExitCode == 0 {
				t.Fatalf("accepted %s: %s", mode, &diagnostics)
			}
			if called != (mode == "zero tests" || mode == "missing report") {
				t.Fatalf("unexpected execution %t", called)
			}
		})
	}
}

func TestPythonE2ERealDiscovery(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	const passing = `import unittest
class Check(unittest.TestCase):
    def test_ok(self):
        print("python stdout")
    @unittest.expectedFailure
    def test_expected_failure(self):
        self.fail("expected")
    @unittest.skip("unavailable")
    def test_skip(self):
        pass
`
	const failing = `import unittest
class Check(unittest.TestCase):
    def test_bad(self):
        print("python stdout")
        for value in (1, 2):
            with self.subTest(value=value):
                self.fail("subtest failure")
    @unittest.expectedFailure
    def test_unexpected_success(self):
        pass
`
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm")
	for _, tc := range []struct {
		name, source, config, wantOut, wantErr string
		code                                   int
	}{
		{name: "empty", wantErr: "no e2e tests found", code: 1},
		{name: "summary", source: passing, config: `devOutput: {color: "auto", style: "summary", showPassed: true}`,
			wantOut: "TEST \x1b[32mPASS\x1b[0m duration="},
		{name: "per test", source: passing, config: `devOutput: {color: "false", style: "per_test", showPassed: true}`,
			wantOut: "✓ test_example.Check.test_ok"},
		{name: "hide passes", source: passing, config: `devOutput: {showPassed: false}`},
		{name: "failures", source: failing, config: `devOutput: {color: "false", style: "per_test", showPassed: false}`,
			wantOut: "✗ test_example.Check.test_bad", wantErr: "tests=2 failed=2 skipped=0", code: 1},
		{name: "fixture error", source: "import unittest\nclass Check(unittest.TestCase):\n @classmethod\n def setUpClass(cls): raise RuntimeError('setup error')\n def test_example(self): pass\n",
			wantErr: "tests=1 failed=1 skipped=0", code: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupTooling(t, `e2e: {runtime: "python3"}`+"\n"+tc.config)
			if err := os.WriteFile("e2e/test_example.py", []byte(tc.source), 0o644); err != nil {
				t.Fatal(err)
			}
			var out, diagnostics bytes.Buffer
			result := Run([]string{"e2e"}, &out, &diagnostics)
			if result.ExitCode != tc.code || !strings.Contains(out.String(), tc.wantOut) ||
				!strings.Contains(diagnostics.String(), tc.wantErr) {
				t.Fatalf("%+v stdout=%q stderr=%q", result, &out, &diagnostics)
			}
			if tc.wantOut == "" && out.Len() > 0 || tc.wantErr == "" && diagnostics.Len() > 0 {
				t.Fatalf("unexpected output: stdout=%q stderr=%q", &out, &diagnostics)
			}
			if tc.name == "summary" && (!strings.Contains(out.String(), "tests=3 failed=0 skipped=2") || strings.Count(out.String(), "\n") != 1) {
				t.Fatalf("unexpected summary: %q", &out)
			}
			if tc.name == "per test" && !strings.Contains(out.String(), "↷ test_example.Check.test_skip") {
				t.Fatalf("missing skip: %q", &out)
			}
			if tc.name == "failures" && (!strings.Contains(diagnostics.String(), "subtest failure") || !strings.Contains(diagnostics.String(), "python stdout")) {
				t.Fatalf("missing failure diagnostics: %q", &diagnostics)
			}
		})
	}
}

func TestBunToolingRealExecution(t *testing.T) {
	if _, err := exec.LookPath("bun"); err != nil {
		t.Skip("bun is not installed")
	}
	setupTooling(t, `e2e: {runtime: "bun"}
script: {runtime: "bun"}
devOutput: {style: "per_test", color: "false"}`)
	const bunSuite = "import {test,expect} from 'bun:test'; test('works',()=>expect(1+1).toBe(2)); test.skip('skipped',()=>{});"
	if err := os.WriteFile("e2e/example.test.ts", []byte(bunSuite), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("script/example.ts", []byte("console.log(Bun.argv.slice(2).join('|')); process.exit(9);"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	if result := Run([]string{"e2e"}, &out, &diagnostics); result.ExitCode != 0 ||
		!strings.Contains(out.String(), "tests=2 failed=0 skipped=1") || !strings.Contains(out.String(), "↷ ") {
		t.Fatalf("%+v stdout=%q stderr=%q", result, &out, &diagnostics)
	}
	if err := os.WriteFile("e2e/example.test.ts", []byte(bunSuite+`test('fails',()=>expect("actual").toBe("expected"));`), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	diagnostics.Reset()
	if result := Run([]string{"e2e"}, &out, &diagnostics); result.ExitCode != 1 ||
		!strings.Contains(out.String(), "✗ ") || !strings.Contains(diagnostics.String(), "TEST FAIL") ||
		!strings.Contains(diagnostics.String(), "tests=3 failed=1 skipped=1") || !strings.Contains(diagnostics.String(), "Expected:") {
		t.Fatalf("%+v stdout=%q stderr=%q", result, &out, &diagnostics)
	}
	out.Reset()
	diagnostics.Reset()
	result := Run([]string{"script", "example.ts", "--", "--flag", "hello world"}, &out, &diagnostics)
	if result.ExitCode != 9 || !strings.Contains(out.String(), "--flag|hello world") {
		t.Fatalf("%+v %s %s", result, &out, &diagnostics)
	}
}

func TestBunDependenciesFailBeforeExecution(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	setupTooling(t, `e2e: {runtime: "bun", dependencies: {root: "e2e"}}
devOutput: {color: true, showPassed: false}`)
	old := runToolingCapture
	t.Cleanup(func() { runToolingCapture = old })
	calls := 0
	runToolingCapture = func(name string, args, env []string, dir string) (string, string, error) {
		calls++
		if name != "bun" || !contains(args, "--frozen-lockfile") || !contains(args, "--ignore-scripts") {
			t.Fatalf("unexpected install %s %v", name, args)
		}
		return "", "stale lockfile", fmt.Errorf("install failed")
	}
	var out, diagnostics bytes.Buffer
	if result := Run([]string{"e2e"}, &out, &diagnostics); result.ExitCode == 0 || calls != 0 {
		t.Fatalf("missing lockfile installed dependencies: %+v calls=%d", result, calls)
	}
	for _, name := range []string{"package.json", "bun.lock"} {
		if err := os.WriteFile(filepath.Join("e2e", name), []byte("locked"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	diagnostics.Reset()
	if result := Run([]string{"e2e"}, &out, &diagnostics); result.ExitCode == 0 || calls != 1 ||
		!strings.Contains(diagnostics.String(), "stale lockfile") ||
		!strings.Contains(diagnostics.String(), "TEST \x1b[31mFAIL\x1b[0m duration=") {
		t.Fatalf("%+v calls=%d %s", result, calls, &diagnostics)
	}
}
