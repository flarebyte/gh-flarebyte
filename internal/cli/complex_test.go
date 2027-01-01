package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const complexFixture = `[{"Files":[
	{"Location":"small.go","Code":99,"Lines":110,"Complexity":500},
	{"Location":"z.go","Code":100,"Complexity":30},
	{"Location":"a_test.go","Code":100,"Complexity":30},
	{"Location":"e2e/smoke.cts","Code":100,"Complexity":15},
	{"Location":"script/helpers.d.ts","Code":100,"Complexity":23},
	{"Location":"script/a.py","Code":100,"Complexity":21},
	{"Location":"script/a.py","Code":100,"Complexity":21},
	{"Location":"e2e/b.py","Code":100,"Complexity":11},
	{"Location":"script2/outside.py","Code":100,"Complexity":120},
	{"Location":"outside.ts","Code":100,"Complexity":101},
	{"Location":"script/a | b.mts","Code":100,"Complexity":18}
]}]`

func TestComplexCommand(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".gh-flarebyte.cue", []byte(testConfigCue()+"\ncomplex: {maxFiles: {go: 1, python: 2}}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := runCommandCapture
	t.Cleanup(func() { runCommandCapture = original })
	calls := 0
	runCommandCapture = func(name string, args, _ []string) (string, string, error) {
		calls++
		if name != "scc" {
			t.Fatalf("unexpected executable %s", name)
		}
		if slices.Equal(args, []string{"--no-config", "--help"}) {
			return "", "", nil
		}
		want := []string{"--by-file", "--format", "json", "--no-config", "--include-ext", "go,py,ts,tsx,mts,cts,d.ts", "--count-as", "mts:TypeScript,cts:TypeScript", "."}
		if !slices.Equal(args, want) {
			t.Fatalf("unexpected args %v", args)
		}
		return complexFixture, "", nil
	}

	var gotJSON, gotYAML complexReport
	for _, flags := range [][]string{nil, {"--format", "json"}, {"--format", "yaml"}} {
		var stdout, stderr bytes.Buffer
		result := Run(append([]string{"complex"}, flags...), &stdout, &stderr)
		if result.ExitCode != ExitOK || stderr.Len() != 0 {
			t.Fatalf("failed %v: %+v: %s", flags, result, &stderr)
		}
		switch {
		case len(flags) == 0:
			if !strings.Contains(stdout.String(), "a &#124; b.mts") || !strings.Contains(stdout.String(), "| 30 | 100 | a&#95;test.go |") {
				t.Fatalf("unexpected Markdown: %s", &stdout)
			}
		case flags[1] == "json":
			if err := json.Unmarshal(stdout.Bytes(), &gotJSON); err != nil {
				t.Fatal(err)
			}
		case flags[1] == "yaml":
			if err := yaml.Unmarshal(stdout.Bytes(), &gotYAML); err != nil {
				t.Fatal(err)
			}
		}
	}
	want := complexReport{Languages: []complexLanguage{
		{"go", []complexFile{{"a_test.go", 100, 30}}},
		{"python", []complexFile{{"script/a.py", 100, 21}, {"e2e/b.py", 100, 11}}},
		{"typescript", []complexFile{{"script/helpers.d.ts", 100, 23}, {"script/a | b.mts", 100, 18}, {"e2e/smoke.cts", 100, 15}}},
	}}
	if calls != 6 || !reflect.DeepEqual(gotJSON, want) || !reflect.DeepEqual(gotYAML, want) {
		t.Fatalf("unexpected reports after %d calls: JSON %#v, YAML %#v", calls, gotJSON, gotYAML)
	}

	var stdout, stderr bytes.Buffer
	result := Run([]string{"complex", "--format", "text"}, &stdout, &stderr)
	if result.ExitCode != ExitUsage || calls != 6 || stdout.Len() != 0 {
		t.Fatalf("invalid format was not rejected: %+v", result)
	}
}

func TestComplexScannerErrorsAndEmptyReport(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".gh-flarebyte.cue", []byte(testConfigCue()), 0o600); err != nil {
		t.Fatal(err)
	}
	original := runCommandCapture
	t.Cleanup(func() { runCommandCapture = original })
	failed := errors.New("failed")
	for _, tc := range []struct {
		name, report, probeDiag, want string
		probeErr, scanErr             error
		code                          int
	}{
		{name: "legacy", report: "[]", probeDiag: "unknown flag: --no-config", probeErr: failed, code: ExitOK},
		{name: "no binary", probeErr: exec.ErrNotFound, want: "scc was not found on PATH", code: ExitFailure},
		{name: "bad probe", probeErr: failed, want: "compatibility check failed", code: ExitFailure},
		{name: "bad scan", scanErr: failed, want: "scan failed", code: ExitFailure},
		{name: "bad JSON", report: "{", want: "invalid scc report", code: ExitFailure},
		{name: "null JSON", report: "null", want: "expected an array", code: ExitFailure},
		{name: "missing files", report: "[{}]", want: "missing Files array", code: ExitFailure},
		{name: "missing score", report: `[{"Files":[{"Location":"a.go","Code":100}]}]`, want: "invalid scc file record", code: ExitFailure},
		{name: "outside repo", report: `[{"Files":[{"Location":"../a.go","Code":100,"Complexity":1}]}]`, want: "invalid scc file record", code: ExitFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runCommandCapture = func(_ string, args, _ []string) (string, string, error) {
				if slices.Equal(args, []string{"--no-config", "--help"}) {
					return "", tc.probeDiag, tc.probeErr
				}
				if tc.probeErr != nil && (tc.name != "legacy" || slices.Contains(args, "--no-config")) {
					t.Fatalf("unexpected scan after probe: %v", args)
				}
				return tc.report, "", tc.scanErr
			}
			var stdout, stderr bytes.Buffer
			result := Run([]string{"complex", "--format", "yaml"}, &stdout, &stderr)
			if result.ExitCode != tc.code || !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("unexpected result: %+v, stderr %q", result, stderr.String())
			}
			if tc.code == ExitOK && (stdout.String() != "languages: []\n" || stderr.Len() != 0) {
				t.Fatalf("bad empty report: %s", &stdout)
			}
			if tc.code != ExitOK && stdout.Len() != 0 {
				t.Fatalf("unexpected report on failure: %s", &stdout)
			}
		})
	}
	if !strings.Contains(complexInstallMessage("darwin"), "brew install scc") || strings.Contains(complexInstallMessage("windows"), "brew install") {
		t.Fatal("unexpected platform installation guidance")
	}
}

func TestComplexCustomScopeAndMainLanguage(t *testing.T) {
	t.Chdir(t.TempDir())
	cue := strings.Replace(testConfigCue(), `language:     "go"`, "language: \"typescript\"\n\tmode: \"library\"", 1)
	cue = strings.Replace(cue, "\ttargets: [\n\t\t\"linux-amd64\",\n\t]\n", "", 1)
	cue = strings.Replace(cue, "includeChecksums: true", "includeArtifacts: false\n\tincludeChecksums: true", 1)
	cue += "\nscript: {runtime: \"bun\", root: \"tools\"}\ne2e: {runtime: \"bun\", root: \"tools/checks\"}\ncomplex: {minCodeLines: 0}\n"
	if err := os.WriteFile(".gh-flarebyte.cue", []byte(cue), 0o600); err != nil {
		t.Fatal(err)
	}
	original := runCommandCapture
	t.Cleanup(func() { runCommandCapture = original })
	runCommandCapture = func(_ string, _ []string, _ []string) (string, string, error) {
		return `[{"Files":[
			{"Location":"outside.ts","Code":1,"Complexity":10},
			{"Location":"tools/checks/inside.ts","Code":2,"Complexity":8},
			{"Location":"tools/checks/inside.py","Code":2,"Complexity":7},
			{"Location":"script/outside.py","Code":100,"Complexity":100},
			{"Location":"tools2/outside.py","Code":100,"Complexity":100}
		]}]`, "", nil
	}
	var stdout, stderr bytes.Buffer
	result := Run([]string{"complex", "--format", "json"}, &stdout, &stderr)
	if result.ExitCode != ExitOK {
		t.Fatalf("failed: %+v: %s", result, &stderr)
	}
	var report complexReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	want := complexReport{Languages: []complexLanguage{
		{"typescript", []complexFile{{"outside.ts", 1, 10}, {"tools/checks/inside.ts", 2, 8}}},
		{"python", []complexFile{{"tools/checks/inside.py", 2, 7}}},
	}}
	if !reflect.DeepEqual(report, want) {
		t.Fatalf("unexpected report: %#v", report)
	}
}
