package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDocCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a shell executable")
	}
	for _, tc := range []struct {
		name, config, failPhase, status string
		missing, noColor, noManifests   bool
		args                            []string
		code                            int
	}{
		{name: "defaults", status: "DOC PASS"},
		{name: "custom and color", config: "doc: { inputDir: \"custom meta\" }\ndevOutput: { color: \"true\" }", status: "DOC \x1b[32mPASS\x1b[0m"},
		{name: "NO_COLOR", config: "devOutput: { color: \"true\" }", noColor: true, status: "DOC PASS"},
		{name: "no manifests", noManifests: true, status: "DOC FAIL", code: ExitFailure},
		{name: "hide pass", config: "devOutput: { showPassed: false }"},
		{name: "validate fails", failPhase: "validate", status: "DOC FAIL", code: ExitFailure},
		{name: "generate fails", failPhase: "generate", config: "devOutput: { color: \"true\" }", status: "DOC \x1b[31mFAIL\x1b[0m", code: ExitFailure},
		{name: "missing flyb", missing: true, status: "DOC FAIL", code: ExitFailure},
		{name: "usage", args: []string{"extra"}, code: ExitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			t.Setenv("PATH", dir)
			t.Setenv("TERM", "dumb")
			t.Setenv("NO_COLOR", "")
			if tc.noColor {
				t.Setenv("NO_COLOR", "1")
			}
			t.Setenv("FLYB_FAIL_PHASE", tc.failPhase)
			inputDir := "doc"
			if strings.Contains(tc.config, "inputDir") {
				inputDir = "custom meta"
			}
			if tc.config != "" {
				writeDocFixture(t, ".gh-flarebyte.cue", testConfigCue()+"\n"+tc.config+"\n", 0o644)
			}
			names := []string{"design-meta/app.cue", "design-meta/examples/skip.cue", "skip.cue", "skip.txt"}
			if !tc.noManifests {
				names = append(names, "nested/deeper/other.flyb.cue", "design-meta/app.flyb.cue")
			}
			for _, name := range names {
				writeDocFixture(t, filepath.Join(inputDir, name), "", 0o644)
			}
			writeDocFixture(t, "outside/skip.flyb.cue", "", 0o644)
			if !tc.missing {
				writeDocFixture(t, "flyb", `#!/bin/sh
for arg do manifest=$arg; done
printf '%s %s\n' "$1" "${manifest##*/}"
if [ "$1" = "$FLYB_FAIL_PHASE" ] && [ "${manifest##*/}" = "other.flyb.cue" ]; then
  printf 'flyb diagnostic\n' >&2
  exit 9
fi
`, 0o755)
			}
			var stdout, stderr bytes.Buffer
			result := Run(append([]string{"doc"}, tc.args...), &stdout, &stderr)
			if result.ExitCode != tc.code {
				t.Fatalf("exit = %d, want %d; stderr = %s", result.ExitCode, tc.code, &stderr)
			}
			if tc.code == ExitOK || tc.failPhase != "" {
				want := "validate app.flyb.cue\nvalidate other.flyb.cue\n"
				if tc.failPhase != "validate" {
					want += "generate app.flyb.cue\ngenerate other.flyb.cue\n"
				}
				expected := want
				if tc.code == ExitOK && tc.status != "" {
					expected += tc.status + " duration="
				}
				if !strings.HasPrefix(stdout.String(), expected) ||
					(expected == want && stdout.String() != want) {
					t.Fatalf("stdout = %q, want prefix %q", &stdout, expected)
				}
			}
			if tc.code == ExitFailure && !strings.Contains(stderr.String(), tc.status+" duration=") {
				t.Fatalf("missing failure summary in %q", &stderr)
			}
			if tc.failPhase != "" && (!strings.Contains(stderr.String(), "flyb diagnostic") ||
				!strings.Contains(stderr.String(), "flyb "+tc.failPhase) ||
				!strings.Contains(stderr.String(), "other.flyb.cue")) {
				t.Fatalf("missing failure context in %q", &stderr)
			}
			if tc.noManifests && !strings.Contains(stderr.String(), "no Seer or Flyb manifests") {
				t.Fatalf("missing empty-input diagnostic in %q", &stderr)
			}
			if tc.missing && !strings.Contains(stderr.String(), "brew install flarebyte/tap/baldrick-flying-buttress") {
				t.Fatalf("missing installation hint in %q", &stderr)
			}
		})
	}
}

func writeDocFixture(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func TestDocCommandSeer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a shell executable")
	}
	const seerOutput = "seer validate a.seer.cue\nseer validate b.seer.cue\nseer report generate a.seer.cue\nseer report generate b.seer.cue\n"
	const flybOutput = "flyb validate app.flyb.cue\nflyb generate markdown app.flyb.cue\n"
	for _, tc := range []struct {
		name, failPhase, output, diagnostic string
		withFlyb, missingSeer               bool
	}{
		{name: "Seer only", output: seerOutput},
		{name: "Seer runs before Flyb", withFlyb: true, output: seerOutput + flybOutput},
		{name: "Seer missing", withFlyb: true, missingSeer: true, diagnostic: "brew install flarebyte/tap/baldrick-seer"},
		{name: "Seer validation fails", withFlyb: true, failPhase: "validate", output: "seer validate a.seer.cue\n", diagnostic: "seer validate failed"},
		{name: "Seer generation fails", withFlyb: true, failPhase: "report", output: "seer validate a.seer.cue\nseer validate b.seer.cue\nseer report generate a.seer.cue\n", diagnostic: "seer report generate failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			t.Setenv("PATH", dir)
			t.Setenv("NO_COLOR", "1")
			t.Setenv("SEER_FAIL_PHASE", tc.failPhase)
			writeDocFixture(t, ".gh-flarebyte.cue", testConfigCue()+"\ndoc: { inputDir: \"custom docs\" }\n", 0o644)
			writeDocFixture(t, "custom docs/decision-meta/topic/b.seer.cue", "", 0o644)
			writeDocFixture(t, "custom docs/decision-meta/a.seer.cue", "", 0o644)
			if tc.withFlyb {
				writeDocFixture(t, "custom docs/design-meta/app.flyb.cue", "", 0o644)
			}
			const stub = `#!/bin/sh
tool=${0##*/}
printf '%s' "$tool"
while [ "$1" != "--config" ]; do
  printf ' %s' "$1"
  phase=${phase:-$1}
  shift
done
printf ' %s\n' "${2##*/}"
[ "$tool" != "seer" ] || [ "$phase" != "$SEER_FAIL_PHASE" ]
`
			if !tc.missingSeer {
				writeDocFixture(t, "seer", stub, 0o755)
			}
			if tc.withFlyb {
				writeDocFixture(t, "flyb", stub, 0o755)
			}
			var stdout, stderr bytes.Buffer
			result := Run([]string{"doc"}, &stdout, &stderr)
			if tc.diagnostic == "" {
				if result.ExitCode != ExitOK || !strings.HasPrefix(stdout.String(), tc.output+"DOC PASS duration=") || stderr.Len() != 0 {
					t.Fatalf("expected successful generation in order, got exit %d, stdout %q, stderr %q", result.ExitCode, &stdout, &stderr)
				}
				return
			}
			if result.ExitCode != ExitFailure || stdout.String() != tc.output ||
				!strings.Contains(stderr.String(), tc.diagnostic) || !strings.Contains(stderr.String(), "DOC FAIL duration=") {
				t.Fatalf("expected Seer failure, got exit %d, stdout %q, stderr %q", result.ExitCode, &stdout, &stderr)
			}
		})
	}
}
