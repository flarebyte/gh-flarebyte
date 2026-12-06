// purpose: Verify diff handling of Git working-tree and file edge cases.
package cli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"path/filepath"
)

func TestDiffBinaryModesSymlinksAndFences(t *testing.T) {
	diffFixture(t)
	diffTestWrite(t, "binary.bin", "old\x00data")
	diffTestWrite(t, "execute.sh", "echo hi\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "special files")
	diffTestWrite(t, "binary.bin", "new\x00data")
	if err := os.Chmod("execute.sh", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/outside-do-not-read", "link"); err != nil {
		t.Fatal(err)
	}
	diffTestWrite(t, "new.md", "`````\nembedded fence\n`````\n")
	diffTestWrite(t, "new-invalid.bin", "\xffbad")
	diffTestWrite(t, "pipe|line\nname.txt", "safe\n")
	report := diffCollect(t, "head", 10)
	f, d := diffFind(t, report, "binary.bin")
	if !f.Binary || f.Additions != nil || d.Content.Kind != "binary" || d.Content.OldBytes == nil || *d.Content.NewBytes != 8 {
		t.Fatalf("%+v %+v", f, d.Content)
	}
	f, d = diffFind(t, report, "execute.sh")
	if d.Content.Kind != "mode-change" || f.Additions == nil || *f.Additions != 0 {
		t.Fatalf("%+v %+v", f, d.Content)
	}
	f, d = diffFind(t, report, "link")
	if *f.NewMode != "120000" || *d.Content.Text != "/outside-do-not-read" {
		t.Fatalf("%+v %+v", f, d.Content)
	}
	f, _ = diffFind(t, report, "new-invalid.bin")
	if !f.Binary {
		t.Fatal("invalid UTF8 must be binary")
	}
	markdown, err := renderDiff(report, "markdown")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(markdown, []byte("``````markdown")) || bytes.Contains(markdown, []byte("pipe|line\nname.txt")) {
		t.Fatal(string(markdown))
	}
}

func TestDiffRecreatedIndexDeletion(t *testing.T) {
	diffFixture(t)
	diffTestGit(t, "rm", "a.txt")
	diffTestWrite(t, "a.txt", "first\nsecond\nthird\n")
	if r := diffCollect(t, "head", 10); r.HasChanges {
		t.Fatalf("net-zero recreation: %+v", r.Files)
	}
	diffTestWrite(t, "a.txt", "replacement\n")
	r := diffCollect(t, "head", 10)
	f, d := diffFind(t, r, "a.txt")
	if len(r.Files) != 1 || f.Status != "updated" || !strings.Contains(*d.Content.Text, "+replacement") {
		t.Fatalf("%+v %+v", r.Files, d.Content)
	}
}

func TestDiffSparseCheckout(t *testing.T) {
	diffFixture(t)
	diffTestWrite(t, "included/file.txt", "keep\n")
	diffTestWrite(t, "omitted/file.txt", "old\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "directories")
	diffTestGit(t, "checkout", "-b", "feature")
	diffTestWrite(t, "omitted/file.txt", "new\n")
	diffTestWrite(t, "omitted/created.txt", "created\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "omitted changes")
	diffTestGit(t, "sparse-checkout", "init", "--cone")
	diffTestGit(t, "sparse-checkout", "set", "included")
	report := diffCollect(t, "main", 10)
	if len(report.Files) != 2 {
		t.Fatalf("sparse omissions mistaken for deletions: %+v", report.Files)
	}
	f, d := diffFind(t, report, "omitted/created.txt")
	if f.Status != "created" || *d.Content.Text != "created\n" || d.FileHistory.HasLocalChanges {
		t.Fatalf("%+v %+v", f, d)
	}
	_, d = diffFind(t, report, "omitted/file.txt")
	if !strings.Contains(*d.Content.Text, "+new") {
		t.Fatal(*d.Content.Text)
	}
}

func TestDiffDoesNotExecuteGitDrivers(t *testing.T) {
	diffFixture(t)
	diffTestWrite(t, ".gitattributes", "a.txt filter=example diff=example\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "attributes")
	diffTestGit(t, "config", "filter.example.clean", "touch filter-executed; cat")
	diffTestGit(t, "config", "filter.example.process", "touch process-executed; exit 1")
	diffTestGit(t, "config", "filter.example.required", "true")
	diffTestGit(t, "config", "diff.example.command", "touch diff-executed")
	diffTestGit(t, "config", "diff.example.textconv", "touch textconv-executed")
	diffTestGit(t, "config", "core.fsmonitor", "touch fsmonitor-executed")
	diffTestWrite(t, "a.txt", "changed\n")
	if r := diffCollect(t, "head", 10); !r.HasChanges {
		t.Fatal("missing changes")
	}
	for _, name := range []string{"filter-executed", "process-executed", "diff-executed", "textconv-executed", "fsmonitor-executed"} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("driver executed: %s (%v)", name, err)
		}
	}
}

func TestDiffInvalidUTF8Path(t *testing.T) {
	diffFixture(t)
	name := "invalid-\xff.txt"
	if err := os.WriteFile(name, []byte("content\n"), 0o644); err != nil {
		t.Skipf("filesystem does not support non-UTF-8 paths: %v", err)
	}
	report := diffCollect(t, "head", 10)
	if len(report.Files) != 1 || report.Files[0].PathEncoding != "base64" || report.Details[0].PathEncoding != "base64" {
		t.Fatalf("%+v", report.Files)
	}
}

func TestDiffSubmoduleAndUninitializedCheckout(t *testing.T) {
	diffFixture(t)
	source := t.TempDir()
	diffTestGit(t, "-C", source, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(source, "file.txt"), []byte("initial\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diffTestGit(t, "-C", source, "add", ".")
	diffTestGit(t, "-C", source, "-c", "user.name=Diff Test", "-c", "user.email=diff@example.invalid", "commit", "-m", "submodule initial")
	first := diffTestGit(t, "-C", source, "rev-parse", "HEAD")
	diffTestGit(t, "-c", "protocol.file.allow=always", "submodule", "add", source, "module")
	diffTestGit(t, "commit", "-am", "add module")
	diffTestWrite(t, "module/.gitattributes", "file.txt filter=submodule-driver\n")
	diffTestGit(t, "-C", "module", "config", "filter.submodule-driver.clean", "touch submodule-filter-executed; cat")
	diffTestWrite(t, "module/file.txt", "dirty\n")
	report := diffCollect(t, "head", 10)
	f, d := diffFind(t, report, "module")
	if f.Additions != nil || d.Content.Kind != "submodule" || !d.Content.Dirty || *d.Content.NewCommit != first {
		t.Fatalf("%+v %+v", f, d.Content)
	}
	if _, err := os.Stat("module/submodule-filter-executed"); !os.IsNotExist(err) {
		t.Fatalf("submodule filter executed: %v", err)
	}
	diffTestGit(t, "-C", "module", "config", "--unset", "filter.submodule-driver.clean")
	if err := os.Remove("module/.gitattributes"); err != nil {
		t.Fatal(err)
	}
	diffTestGit(t, "-C", "module", "checkout", "--", "file.txt")
	// Move the gitlink while leaving an intentionally uninitialized checkout.
	if err := os.WriteFile(filepath.Join(source, "file.txt"), []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diffTestGit(t, "-C", source, "-c", "user.name=Diff Test", "-c", "user.email=diff@example.invalid", "commit", "-am", "second")
	second := diffTestGit(t, "-C", source, "rev-parse", "HEAD")
	diffTestGit(t, "submodule", "deinit", "-f", "module")
	diffTestGit(t, "update-index", "--cacheinfo", "160000,"+second+",module")
	report = diffCollect(t, "head", 10)
	_, d = diffFind(t, report, "module")
	if *d.Content.OldCommit != first || *d.Content.NewCommit != second || d.Content.Dirty {
		t.Fatalf("%+v", d.Content)
	}
}

func TestDiffFutureHistoryAndDeletedInvalidText(t *testing.T) {
	diffFixture(t)
	diffTestWrite(t, "invalid.txt", "\xffold\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "invalid text")
	if err := os.Remove("invalid.txt"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)
	report, err := collectDiff(context.Background(), diffOptions{Against: "head", Context: 10}, now)
	if err != nil {
		t.Fatal(err)
	}
	f, d := diffFind(t, report, "invalid.txt")
	if !f.Binary || d.Content.OldBytes == nil || *d.Content.OldBytes != 5 || *d.FileHistory.DaysSinceLastCommittedUpdate != 0 || len(report.Warnings) == 0 {
		t.Fatalf("%+v %+v %v", f, d, report.Warnings)
	}
}
