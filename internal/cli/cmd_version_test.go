package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionCommand(t *testing.T) {
	diffFixture(t)
	t.Setenv("NO_COLOR", "")
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	gh := filepath.Join(bin, "gh")
	diffTestWrite(t, gh, `#!/bin/sh
[ "$*" = "release view --repo flarebyte/gh-flarebyte --json tagName" ] || exit 2
printf '{"tagName":"v2.9.0"}\n'
`)
	if err := os.Chmod(gh, 0o700); err != nil {
		t.Fatal(err)
	}
	baseConfig := testConfigCue() + "\ndevOutput: {color: true, showPassed: false}\n"
	mainConfig := strings.Replace(baseConfig, "main.project.yaml", "versions/main.json", 1)
	diffTestWrite(t, ".gh-flarebyte.cue", mainConfig)
	diffTestWrite(t, "versions/main.json", `{"version":"3.0.0"}`)
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "main release version")

	check := func(code int, want ...string) {
		t.Helper()
		var out, diagnostics bytes.Buffer
		result := Run([]string{"version"}, &out, &diagnostics)
		if result.ExitCode != code || (code == ExitOK && diagnostics.Len() != 0) || (code != ExitOK && out.Len() != 0) {
			t.Fatalf("unexpected result %+v stdout=%q stderr=%q", result, &out, &diagnostics)
		}
		line := out.String() + diagnostics.String()
		if strings.Count(line, "\n") != 1 {
			t.Fatalf("expected a single line, got %q", line)
		}
		for _, text := range want {
			if !strings.Contains(line, text) {
				t.Errorf("missing %q in %q", text, line)
			}
		}
	}
	check(ExitOK, "VERSION \x1b[32mPASS\x1b[0m", `current=3.0.0 main=3.0.0 latest="v2.9.0"`)

	diffTestGit(t, "checkout", "-b", "feature")
	diffTestWrite(t, ".gh-flarebyte.cue", baseConfig)
	diffTestWrite(t, "main.project.yaml", "tags:\n  version: 3.0.0\n")
	check(ExitFailure, "VERSION \x1b[31mFAIL\x1b[0m", `current=3.0.0 main=3.0.0 latest="v2.9.0"`, `increment the version in "main.project.yaml"`)

	t.Setenv("NO_COLOR", "1")
	diffTestWrite(t, "main.project.yaml", "version: 2.0.0\n")
	check(ExitOK, "VERSION PASS", `current=2.0.0 main=3.0.0 latest="v2.9.0"`)

	diffTestGit(t, "update-ref", "refs/remotes/origin/main", "refs/heads/main")
	diffTestGit(t, "branch", "-D", "main")
	literal := strings.Replace(baseConfig, `versionSource:    "main.project.yaml"`, `version: "3.0.1"`, 1)
	diffTestWrite(t, ".gh-flarebyte.cue", literal)
	check(ExitOK, `current=3.0.1 main=3.0.0 latest="v2.9.0"`)

	diffTestWrite(t, gh, "#!/bin/sh\nexit 1\n")
	check(ExitOK, `current=3.0.1 main=3.0.0 latest="unavailable"`)

	diffTestGit(t, "update-ref", "-d", "refs/remotes/origin/main")
	check(ExitFailure, `current=3.0.1 main=unavailable latest="unavailable"`, "Fetch origin/main")

	diffTestWrite(t, ".gh-flarebyte.cue", mainConfig)
	diffTestGit(t, "rm", "versions/main.json")
	diffTestGit(t, "commit", "-m", "Remove the committed version source")
	diffTestGit(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	diffTestWrite(t, ".gh-flarebyte.cue", literal)
	check(ExitOK, "VERSION PASS", `current=3.0.1 main=unavailable latest="unavailable"`)

	diffTestWrite(t, ".gh-flarebyte.cue", mainConfig)
	diffTestWrite(t, "versions/main.json", `{"version":"invalid"}`)
	diffTestGit(t, "add", "versions/main.json")
	diffTestGit(t, "commit", "-m", "Commit an invalid version source")
	diffTestGit(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	diffTestWrite(t, ".gh-flarebyte.cue", literal)
	check(ExitFailure, `current=3.0.1 main=unavailable latest="unavailable"`, "main release version")

	diffTestGit(t, "add", ".gh-flarebyte.cue")
	diffTestGit(t, "commit", "-m", "Use a literal version on main")
	diffTestGit(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	diffTestWrite(t, ".gh-flarebyte.cue", baseConfig)
	diffTestWrite(t, "main.project.yaml", "version: 3.0.2\n")
	check(ExitOK, `current=3.0.2 main=3.0.1 latest="unavailable"`)
}

func TestVersionReadsCommittedCargoWorkspace(t *testing.T) {
	diffFixture(t)
	cfg := strings.Replace(testConfigCue(), "main.project.yaml", "packages/app/Cargo.toml", 1)
	diffTestWrite(t, ".gh-flarebyte.cue", cfg)
	diffTestWrite(t, "packages/app/Cargo.toml", "[package]\nname = 'example'\nversion.workspace = true\n")
	diffTestWrite(t, "Cargo.toml", "[workspace]\nmembers = ['packages/app']\n[workspace.package]\nversion = '1.0.0'\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "Cargo workspace version")
	diffTestGit(t, "checkout", "-b", "feature")
	diffTestWrite(t, "Cargo.toml", "[workspace]\nmembers = ['packages/app']\n[workspace.package]\nversion = '2.0.0'\n")
	literal := strings.Replace(cfg, `versionSource:    "packages/app/Cargo.toml"`, `version: "2.0.0"`, 1)
	diffTestWrite(t, ".gh-flarebyte.cue", literal)
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	gh := filepath.Join(bin, "gh")
	diffTestWrite(t, gh, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(gh, 0o700); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	result := Run([]string{"version"}, &out, &diagnostics)
	if result.ExitCode != ExitOK || !strings.Contains(out.String(), "current=2.0.0 main=1.0.0") {
		t.Fatalf("unexpected result %+v stdout=%q stderr=%q", result, &out, &diagnostics)
	}
}
