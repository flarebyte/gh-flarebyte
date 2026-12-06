// purpose: Verify Cargo test parsing, custom harness handling, and coverage policy.
package cli

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"path/filepath"
)

func TestRustReports(t *testing.T) {
	report, err := parseRustTests(rustPrettyTests)
	if err != nil || report.Tests != 3 || report.Skipped != 1 {
		t.Fatalf("%+v %v", report, err)
	}
	report, err = parseRustTests("test failing ... FAILED\ntest result: FAILED. 0 passed; 1 failed; 0 ignored;\n")
	if err != nil || report.Failed != 1 {
		t.Fatalf("%+v %v", report, err)
	}
	for _, text := range []string{"", "custom harness", "test result: ok. 1 passed; 0 failed; 0 ignored;"} {
		if _, err := parseRustTests(text); err == nil {
			t.Fatalf("accepted report %q", text)
		}
	}
	root := t.TempDir()
	lcov := "SF:" + filepath.Join(root, "src", "a.rs") + "\nLF:10\nLH:10\nend_of_record\nSF:" + filepath.Join(root, "src", "b.rs") + "\nLF:30\nLH:10\nend_of_record\nSF:" + filepath.Join(root, "target", "generated.rs") + "\nLF:100\nLH:0\nend_of_record\nSF:" + filepath.Join(t.TempDir(), "dependency.rs") + "\nLF:100\nLH:0\nend_of_record\n"
	percent, details, err := parseRustCoverage(lcov, root)
	if err != nil || percent != 50 || len(details) != 2 || details[0].Label != "src/a.rs" {
		t.Fatalf("%v %v %v", percent, details, err)
	}
	for _, text := range []string{"", "SF:src/a.rs\nLF:10\nLH:11", "SF:src/a.rs\nLF:-1\nLH:0", "SF:src/a.rs\nLF:NaN\nLH:0", "SF:src/a.rs\nLF:10"} {
		if _, _, err := parseRustCoverage(text, root); err == nil {
			t.Fatalf("accepted LCOV %q", text)
		}
	}
}

func TestRustCustomHarness(t *testing.T) {
	project := setupRust(t, "library")
	stubRust(t, project)
	if err := os.WriteFile("Cargo.toml", []byte("[package]\nname='rust-demo'\nversion='1.2.3'\n[[test]]\nname='custom'\nharness=false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	res := Run([]string{"test", "--style", "per_test"}, &out, &errOut)
	if res.ExitCode != ExitFailure || !strings.Contains(errOut.String(), "harness=false") {
		t.Fatalf("%+v %s", res, &errOut)
	}
	if res := Run([]string{"test", "--style", "summary"}, &out, &errOut); res.ExitCode != ExitOK {
		t.Fatalf("%+v %s", res, &errOut)
	}
}

func TestRustCoveragePolicy(t *testing.T) {
	for _, enforce := range []bool{true, false} {
		t.Run(fmt.Sprint(enforce), func(t *testing.T) {
			project := setupRust(t, "library")
			stubRust(t, project)
			cfg := rustConfigCue("library") + fmt.Sprintf("\ncoverage: { min: 80, enforceMin: %t }\n", enforce)
			if err := os.WriteFile(".gh-flarebyte.cue", []byte(cfg), 0o644); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			res := Run([]string{"cov"}, &out, &errOut)
			if (res.ExitCode != ExitOK) != enforce {
				t.Fatalf("%+v stdout=%s stderr=%s", res, &out, &errOut)
			}
			out.Reset()
			errOut.Reset()
			res = Run([]string{"cov", "--min", "60", "--failed-only"}, &out, &errOut)
			if res.ExitCode != ExitOK || out.Len() != 0 {
				t.Fatalf("%+v stdout=%s stderr=%s", res, &out, &errOut)
			}
		})
	}
}
