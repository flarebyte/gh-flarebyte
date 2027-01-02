package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const metadataPythonTOML = `[project]
name = "example-project"
version = "1.2.3"
requires-python = ">=3.10"
[build-system]
build-backend = "hatchling.build"
requires = ["hatchling"]
`

func TestPythonMetadataBuildVerifiesBeforePublishing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("metadata generation requires atomic replacement")
	}
	diffFixture(t)
	cfg := strings.Replace(metadataConfig(), "	versionInfo: { path: \"build_info_generated.go\" }", "\trunTests: true\n\tmode: \"package\"", 1)
	cfg = strings.Replace(cfg, `language:     "go"`, `language:     "python"`, 1)
	cfg = strings.Replace(cfg, "	targets: [\n		\"linux-amd64\",\n	]\n", "", 1)
	diffTestWrite(t, ".gh-flarebyte.cue", cfg)
	diffTestWrite(t, "pyproject.toml", metadataPythonTOML)
	diffTestWrite(t, "uv.lock", "version = 1\n")
	diffTestWrite(t, "main.project.yaml", "version: 1.2.3\n")
	diffTestWrite(t, "src/example/__init__.py", "")
	diffTestWrite(t, ".gitignore", "/.flarebyte/\n/build/\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "prepare Python project")
	commit := diffTestGit(t, "rev-parse", "HEAD")
	project := pythonMetadataProject{name: "example-project", version: "1.2.3", modulePath: "src/example/_build_info_generated.py"}

	runMetadataCommand(t, ExitUsage, "Python generation requires --artifact", "version", "generate", "--commit", commit)
	runMetadataCommand(t, ExitOK, "", "version", "generate", "--artifact", "wheel", "--commit", commit)
	path := filepath.Join(".flarebyte", "build-info", "python", "wheel", pythonGeneratedModule)
	dormant, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(dormant, []byte(`\"model\":\"runtime\"`)) {
		t.Fatalf("unexpected standalone data: %s", dormant)
	}

	previous := runPythonSnapshot
	t.Cleanup(func() { runPythonSnapshot = previous })
	var calls []string
	breakSDist := false
	runPythonSnapshot = func(_ context.Context, root string, _ []string, args ...string) error {
		switch args[0] {
		case "run":
			calls = append(calls, args[0])
			if strings.HasPrefix(args[len(args)-1], "--junit-xml=") {
				diffTestWrite(t, strings.TrimPrefix(args[len(args)-1], "--junit-xml="),
					`<testsuite tests="1"><testcase name="case" classname="tests.example"/></testsuite>`)
			}
			if args[1] != "--locked" {
				t.Errorf("uv run lost its lock: %v", args)
			}
			return nil
		case "build":
			kind := strings.TrimPrefix(args[2], "--")
			calls = append(calls, kind)
			if args[1] != "--no-sources" || args[len(args)-1] != "." || root == "." {
				t.Errorf("unexpected build command: root=%q args=%v", root, args)
			}
			if _, err := os.Stat(filepath.Join(root, path)); !os.IsNotExist(err) {
				t.Errorf("dormant metadata entered the staged build: %v", err)
			}
			data, err := os.ReadFile(filepath.Join(root, project.modulePath))
			if err != nil {
				return err
			}
			model := "runtime"
			if kind == "sdist" {
				model = "source"
			}
			if !bytes.Contains(data, []byte(`\"model\":\"`+model+`\"`)) {
				t.Errorf("wrong %s metadata: %s", kind, data)
			}
			if breakSDist && kind == "sdist" {
				return errors.New("injected sdist failure")
			}
			writePythonTestArchive(t, args[4], project, kind, data, "")
			return nil
		default:
			return errors.New("unexpected uv invocation")
		}
	}
	buildArgs := []string{"build", "--generate-version", "--commit", commit, "--output-dir", "build/with spaces"}
	runMetadataCommand(t, ExitUsage, "--target is not supported", append(slices.Clone(buildArgs), "--target", "linux-amd64")...)
	runMetadataCommand(t, ExitOK, "", buildArgs...)
	if !slices.Equal(calls, []string{"run", "run", "wheel", "sdist"}) {
		t.Fatalf("unexpected uv calls: %v", calls)
	}
	output := filepath.Join("build", "with spaces", "checksums.txt")
	before, err := os.ReadFile(output)
	if err != nil || strings.Count(string(before), "\n") != 2 {
		t.Fatalf("expected both checksums: %v, %s", err, before)
	}
	breakSDist = true
	runMetadataCommand(t, ExitBuildFailure, "injected sdist failure", buildArgs...)
	after, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("failed build altered previous outputs: %v", err)
	}
	if status := diffTestGit(t, "status", "--porcelain"); status != "" {
		t.Fatalf("build changed the checkout: %s", status)
	}
}

func TestPythonMetadataArchiveVerification(t *testing.T) {
	project := pythonMetadataProject{name: "example-project", version: "1.2.3", modulePath: "src/example/_build_info_generated.py"}
	expected := []byte("generated module\n")
	for _, tc := range []struct{ kind, fault, want string }{
		{"wheel", "", ""},
		{"sdist", "", ""},
		{"wheel", "missing", "missing required member"},
		{"sdist", "missing", "missing required member"},
		{"wheel", "duplicate", "duplicate Python package member"},
		{"sdist", "duplicate", "duplicate Python package member"},
		{"wheel", "wrong bytes", "does not match"},
		{"sdist", "wrong bytes", "does not match"},
		{"wheel", "wrong version", "does not match the project"},
		{"sdist", "wrong version", "does not match the project"},
		{"wheel", "native", "pure py3-none-any"},
		{"wheel", "installed alias", "aliases protected install path"},
		{"wheel", "metadata alias", "aliases protected install path"},
		{"sdist", "link", "invalid source distribution member"},
	} {
		t.Run(tc.kind+"/"+tc.fault, func(t *testing.T) {
			built, fresh := t.TempDir(), t.TempDir()
			writePythonTestArchive(t, built, project, tc.kind, expected, tc.fault)
			_, err := stagePythonMetadataArtifact(built, fresh, project, tc.kind, expected)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
			files, readErr := os.ReadDir(fresh)
			if readErr != nil || (err != nil && len(files) > 0) {
				t.Fatalf("failed verification copied an artifact: %v, %v", files, readErr)
			}
		})
	}
}

func writePythonTestArchive(t *testing.T, dir string, project pythonMetadataProject, kind string, data []byte, fault string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	stem := normalizedPythonName(project.name) + "-" + project.version
	module := project.modulePath
	version := project.version
	if fault == "wrong version" {
		version = "9.0.0"
	}
	metadata := []byte("Name: " + project.name + "\nVersion: " + version + "\n\n")
	if fault == "wrong bytes" {
		data = []byte("unexpected\n")
	}
	if kind == "wheel" {
		file, err := os.Create(filepath.Join(dir, stem+"-py3-none-any.whl"))
		if err != nil {
			t.Fatal(err)
		}
		archive := zip.NewWriter(file)
		add := func(name string, content []byte) {
			entry, err := archive.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write(content); err != nil {
				t.Fatal(err)
			}
		}
		module = strings.TrimPrefix(module, "src/")
		if fault != "missing" {
			add(module, data)
		}
		if fault == "duplicate" {
			add(module, data)
		}
		if fault == "installed alias" {
			add(stem+".data/purelib/"+module, []byte("different installed data"))
		}
		if fault == "metadata alias" {
			add(stem+".data/platlib/"+stem+".dist-info/METADATA", metadata)
		}
		wheelTag := "py3-none-any"
		if fault == "native" {
			wheelTag = "cp312-cp312-linux_x86_64"
		}
		add(stem+".dist-info/WHEEL", []byte("Root-Is-Purelib: true\nTag: "+wheelTag+"\n\n"))
		add(stem+".dist-info/METADATA", metadata)
		if err := errors.Join(archive.Close(), file.Close()); err != nil {
			t.Fatal(err)
		}
		return
	}
	file, err := os.Create(filepath.Join(dir, stem+".tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	compressed := gzip.NewWriter(file)
	archive := tar.NewWriter(compressed)
	add := func(name string, content []byte, link bool) {
		header := &tar.Header{Name: stem + "/" + name, Mode: 0o644, Size: int64(len(content))}
		if link {
			header.Typeflag, header.Linkname, header.Size = tar.TypeSymlink, "elsewhere", 0
		}
		if err := archive.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if !link {
			if _, err := archive.Write(content); err != nil {
				t.Fatal(err)
			}
		}
	}
	if fault != "missing" {
		add(module, data, fault == "link")
	}
	if fault == "duplicate" {
		add(module, data, false)
	}
	add("PKG-INFO", metadata, false)
	if err := errors.Join(archive.Close(), compressed.Close(), file.Close()); err != nil {
		t.Fatal(err)
	}
}
