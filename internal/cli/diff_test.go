// purpose: Verify diff CLI arguments, baselines, and repository change summaries.
package cli

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
	"os/exec"
	"path/filepath"
)

func diffFixture(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_AUTHOR_DATE", "2026-11-10T14:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-11-10T14:00:00Z")
	diffTestGit(t, "init", "-b", "main")
	diffTestGit(t, "config", "user.name", "Diff Test")
	diffTestGit(t, "config", "user.email", "diff@example.invalid")
	diffTestGit(t, "config", "core.autocrlf", "false")
	diffTestWrite(t, "a.txt", "first\nsecond\nthird\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "initial")
}
func diffTestGit(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
func diffTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
func diffCollect(t *testing.T, against string, contextLines int) diffReport {
	t.Helper()
	now := time.Date(2026, 11, 14, 14, 0, 0, 0, time.UTC)
	report, err := collectDiff(context.Background(), diffOptions{Against: against, Context: contextLines}, now)
	if err != nil {
		t.Fatal(err)
	}
	return report
}
func diffFind(t *testing.T, report diffReport, path string) (diffFile, diffDetail) {
	t.Helper()
	for i, f := range report.Files {
		if f.Path == path {
			return f, report.Details[i]
		}
	}
	t.Fatalf("missing %q in %+v", path, report.Files)
	return diffFile{}, diffDetail{}
}

func TestDiffEmptyAndValidation(t *testing.T) {
	diffFixture(t)
	for _, format := range []string{"markdown", "json", "yaml"} {
		var out, stderr bytes.Buffer
		result := Run([]string{"diff", "--format", format}, &out, &stderr)
		if result.ExitCode != 0 || stderr.Len() != 0 {
			t.Fatalf("%+v %s", result, &stderr)
		}
		if format == "markdown" && out.String() != "No changes.\n" {
			t.Fatal(out.String())
		}
		if format == "json" && out.String() != "{\"schemaVersion\":1,\"hasChanges\":false,\"files\":[]}\n" {
			t.Fatal(out.String())
		}
		if format == "yaml" {
			var doc map[string]any
			if err := yaml.Unmarshal(out.Bytes(), &doc); err != nil || len(doc) != 3 {
				t.Fatalf("%v %s", err, &out)
			}
		}
	}
	for _, args := range [][]string{{"--against", "upstream"}, {"--base", "origin/main"}, {"--context", "-1"}, {"--context", "oops"}, {"--format", "xml"}, {"extra"}} {
		var out, stderr bytes.Buffer
		result := Run(append([]string{"diff"}, args...), &out, &stderr)
		if result.ExitCode != ExitUsage || out.Len() != 0 {
			t.Fatalf("%v: %+v %s %s", args, result, &out, &stderr)
		}
	}
}

func TestDiffBaselinesAndContext(t *testing.T) {
	diffFixture(t)
	diffTestGit(t, "checkout", "-b", "feature")
	diffTestWrite(t, "branch.txt", "branch commit\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "branch")
	diffTestGit(t, "checkout", "main")
	diffTestWrite(t, "only-main.txt", "main commit\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "main moved")
	diffTestGit(t, "checkout", "feature")
	if report := diffCollect(t, "head", 10); report.HasChanges {
		t.Fatalf("head includes committed changes: %+v", report.Files)
	}
	report := diffCollect(t, "main", 10)
	if len(report.Files) != 1 || report.Files[0].Path != "branch.txt" {
		t.Fatalf("bad main comparison: %+v", report.Files)
	}
	diffTestWrite(t, "a.txt", "first\nchanged\nthird\n")
	zero := diffCollect(t, "head", 0)
	_, d := diffFind(t, zero, "a.txt")
	if strings.Contains(*d.Content.Text, "\n first\n") || !strings.Contains(*d.Content.Text, "@@ -2 +2 @@") {
		t.Fatal(*d.Content.Text)
	}
	full := diffCollect(t, "head", 10)
	_, d = diffFind(t, full, "a.txt")
	if !strings.Contains(*d.Content.Text, " first") || !strings.Contains(*d.Content.Text, " third") {
		t.Fatal(*d.Content.Text)
	}
	if d.FileHistory.DaysSinceLastCommittedUpdate == nil || *d.FileHistory.DaysSinceLastCommittedUpdate != 4 || !d.FileHistory.HasLocalChanges {
		t.Fatalf("%+v", d.FileHistory)
	}
}

func TestDiffMixedChangesAndNoMutation(t *testing.T) {
	diffFixture(t)
	diffTestWrite(t, "delete.txt", "remove me\n")
	diffTestWrite(t, "staged.txt", "old\n")
	diffTestWrite(t, ".gitignore", "ignored.txt\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "more files")
	diffTestWrite(t, "a.txt", "first\nlocal\nthird\n")
	diffTestGit(t, "add", "a.txt")
	diffTestWrite(t, "a.txt", "first\nfinal\nthird\n")
	diffTestWrite(t, "staged.txt", "staged\n")
	diffTestGit(t, "add", "staged.txt")
	if err := os.Remove("delete.txt"); err != nil {
		t.Fatal(err)
	}
	diffTestWrite(t, "new file.txt", "new content without newline")
	diffTestWrite(t, "ignored.txt", "excluded")
	before, err := os.ReadFile(".git/index")
	if err != nil {
		t.Fatal(err)
	}
	report := diffCollect(t, "head", 10)
	paths := []string{}
	for _, f := range report.Files {
		paths = append(paths, f.Path)
	}
	if !reflect.DeepEqual(paths, []string{"a.txt", "delete.txt", "new file.txt", "staged.txt"}) {
		t.Fatal(paths)
	}
	_, a := diffFind(t, report, "a.txt")
	if !strings.Contains(*a.Content.Text, "+final") || strings.Contains(*a.Content.Text, "+local") {
		t.Fatal(*a.Content.Text)
	}
	f, d := diffFind(t, report, "delete.txt")
	if f.Status != "deleted" || !strings.Contains(*d.Content.Text, "-remove me") {
		t.Fatalf("%+v %+v", f, d)
	}
	f, d = diffFind(t, report, "new file.txt")
	if f.Status != "created" || d.Content.Kind != "full-file" || *d.Content.Text != "new content without newline" || d.FileHistory.LastCommittedUpdate != nil {
		t.Fatalf("%+v %+v", f, d)
	}
	after, err := os.ReadFile(".git/index")
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("index changed")
	}
	diffTestGit(t, "add", "new file.txt")
	if err := os.Remove("new file.txt"); err != nil {
		t.Fatal(err)
	}
	report = diffCollect(t, "head", 10)
	for _, f := range report.Files {
		if f.Path == "new file.txt" {
			t.Fatal("net-zero staged creation included")
		}
	}
	if err = os.Mkdir("nested", 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir("nested")
	nested := diffCollect(t, "head", 10)
	if !reflect.DeepEqual(report.Files, nested.Files) {
		t.Fatal("subdirectory changed paths")
	}
}

func TestDiffErrorsAndDetachedHEAD(t *testing.T) {
	diffFixture(t)
	diffTestGit(t, "checkout", "--detach")
	if report := diffCollect(t, "main", 10); report.HasChanges {
		t.Fatal("detached clean comparison")
	}
	diffTestGit(t, "branch", "-D", "main")
	var out, stderr bytes.Buffer
	result := Run([]string{"diff"}, &out, &stderr)
	if result.ExitCode != ExitFailure || out.Len() != 0 || !strings.Contains(stderr.String(), "local main") {
		t.Fatalf("%+v %s %s", result, &out, &stderr)
	}
	if report := diffCollect(t, "head", 10); report.HasChanges {
		t.Fatal("head requires no main")
	}
	t.Chdir(t.TempDir())
	diffTestGit(t, "init", "-b", "main")
	out.Reset()
	stderr.Reset()
	result = Run([]string{"diff", "--against", "head"}, &out, &stderr)
	if result.ExitCode != ExitFailure || !strings.Contains(stderr.String(), "committed HEAD") {
		t.Fatalf("%+v %s", result, &stderr)
	}
}

func TestDiffConflicts(t *testing.T) {
	diffFixture(t)
	diffTestGit(t, "checkout", "-b", "feature")
	diffTestWrite(t, "a.txt", "feature\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "feature")
	diffTestGit(t, "checkout", "main")
	diffTestWrite(t, "a.txt", "main\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "main")
	if err := exec.Command("git", "merge", "feature").Run(); err == nil {
		t.Fatal("expected conflict")
	}
	var out, stderr bytes.Buffer
	result := Run([]string{"diff", "--against", "head"}, &out, &stderr)
	if result.ExitCode != ExitFailure || out.Len() != 0 || !strings.Contains(stderr.String(), "unmerged") || !strings.Contains(stderr.String(), "a.txt") {
		t.Fatalf("%+v %s %s", result, &out, &stderr)
	}
}
