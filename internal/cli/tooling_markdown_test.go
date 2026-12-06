package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFormatRootMarkdown(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires shell executables")
	}
	for _, tc := range []struct {
		name, toolPath string
		withMarkdown   bool
	}{
		{name: "local Biome", toolPath: localBiomePath, withMarkdown: true},
		{name: "PATH fallback", toolPath: "path/biome", withMarkdown: true},
		{name: "missing Biome", withMarkdown: true},
		{name: "no root Markdown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupTempWorkdirWithConfig(t, testConfigCue())
			root, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", filepath.Join(root, "path"))
			t.Setenv("NO_COLOR", "1")
			writeDocFixture(t, "doc/nested.md", "# Nested", 0o644)
			writeDocFixture(t, "data.json", "{}", 0o644)
			if tc.withMarkdown {
				writeDocFixture(t, "README.md", "# Readme", 0o644)
				writeDocFixture(t, "-release notes.md", "# Notes", 0o644)
			}
			if tc.toolPath != "" {
				writeDocFixture(t, tc.toolPath, "#!/bin/sh\nprintf '%s\\n' \"$@\" > invocation\n", 0o755)
			}
			if tc.toolPath == localBiomePath {
				writeDocFixture(t, "path/biome", "#!/bin/sh\nexit 9\n", 0o755)
			}

			var out, diag bytes.Buffer
			result := Run([]string{"format"}, &out, &diag)
			if tc.withMarkdown && tc.toolPath == "" {
				if result.ExitCode != ExitFailure || out.Len() != 0 ||
					!strings.Contains(diag.String(), "FORMAT FAIL") || !strings.Contains(diag.String(), "brew install biome") {
					t.Fatalf("expected missing Biome error, got %+v stdout=%q stderr=%q", result, &out, &diag)
				}
				return
			}
			if result.ExitCode != ExitOK || !strings.HasPrefix(out.String(), "FORMAT PASS duration=") ||
				strings.Count(out.String(), "\n") != 1 || diag.Len() != 0 {
				t.Fatalf("expected one successful summary, got %+v stdout=%q stderr=%q", result, &out, &diag)
			}
			if tc.toolPath != "" {
				got, err := os.ReadFile("invocation")
				want := strings.Join([]string{"format", "--write", filepath.Join(root, "-release notes.md"), filepath.Join(root, "README.md"), ""}, "\n")
				if err != nil || string(got) != want {
					t.Fatalf("Biome args = %q, want %q (read error: %v)", got, want, err)
				}
			}
		})
	}
}
