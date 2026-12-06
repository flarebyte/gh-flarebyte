package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestE2EStyleCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires shell executables")
	}
	for _, tc := range []struct {
		name, kind, runtime, install, args, buildCommand string
	}{
		{"local Ruff", "lint", "python3", "suite/.venv/bin/ruff", "check .", "go"},
		{"global Ruff", "format", "python3", "path/ruff", "format .", ""},
		{"local Biome", "format", "bun", "node_modules/.bin/biome", "format --write .", ""},
		{"global Biome", "lint", "bun", "path/biome", "lint .", "go"},
		{"missing Ruff", "format", "python3", "", "", ""},
		{"missing Biome", "lint", "bun", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := setupTempWorkdirWithConfig(t, testConfigCue()+"\ne2e: { runtime: \""+tc.runtime+"\", root: \"suite\" }\n")
			if err := os.Mkdir("suite", 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", filepath.Join(dir, "path"))
			t.Setenv("NO_COLOR", "1")
			if tc.install != "" {
				writeDocFixture(t, tc.install, "#!/bin/sh\nprintf '%s\\n' \"$*\" > invocation\n", 0o755)
			}
			if strings.HasPrefix(tc.name, "local ") {
				writeDocFixture(t, "path/"+filepath.Base(tc.install), "#!/bin/sh\nexit 9\n", 0o755)
			}

			old := runCommandCapture
			t.Cleanup(func() { runCommandCapture = old })
			var buildCommand string
			runCommandCapture = func(name string, _ []string, _ []string) (string, string, error) {
				buildCommand = name
				return "", "", nil
			}
			var out, diag bytes.Buffer
			result := Run([]string{tc.kind}, &out, &diag)
			if tc.install == "" {
				tool := "ruff"
				if tc.runtime == "bun" {
					tool = "biome"
				}
				if result.ExitCode != ExitFailure || out.Len() != 0 ||
					!strings.Contains(diag.String(), strings.ToUpper(tc.kind)+" FAIL") ||
					!strings.Contains(diag.String(), "brew install "+tool) || buildCommand != "" {
					t.Fatalf("expected setup failure, got %+v stdout=%q stderr=%q build=%q", result, out.String(), diag.String(), buildCommand)
				}
				return
			}

			invocation, err := os.ReadFile("suite/invocation")
			if result.ExitCode != ExitOK || err != nil || string(invocation) != tc.args+"\n" ||
				!strings.Contains(out.String(), strings.ToUpper(tc.kind)+" PASS") || buildCommand != tc.buildCommand {
				t.Fatalf("got %+v invocation=%q err=%v stdout=%q stderr=%q build=%q", result, invocation, err, out.String(), diag.String(), buildCommand)
			}
		})
	}
}

func TestE2EStyleFailureShowsDiagnostics(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires shell executables")
	}
	setupTempWorkdirWithConfig(t, testConfigCue()+"\ne2e: { runtime: \"python3\" }\n")
	writeDocFixture(t, "e2e/.venv/bin/ruff", "#!/bin/sh\nprintf 'E2E lint diagnostic\\n'\nexit 1\n", 0o755)
	t.Setenv("NO_COLOR", "1")
	var out, diag bytes.Buffer
	result := Run([]string{"lint", "--failed-only"}, &out, &diag)
	if result.ExitCode != ExitFailure || out.Len() != 0 || !strings.Contains(diag.String(), "LINT FAIL") ||
		!strings.Contains(diag.String(), "E2E lint diagnostic") {
		t.Fatalf("got %+v stdout=%q stderr=%q", result, out.String(), diag.String())
	}
}
