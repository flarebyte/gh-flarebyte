// purpose: Verify the contents of packaged tar.gz and zip binaries.
package cli

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestPackageBinaryArchiveTarGzAndZip(t *testing.T) {
	tmpDir := t.TempDir()
	src := filepath.Join(tmpDir, "gh-flarebyte-linux-amd64")
	if err := os.WriteFile(src, []byte("linux-binary"), 0o755); err != nil {
		t.Fatalf("write src failed: %v", err)
	}
	tarGz := filepath.Join(tmpDir, "artifact.tar.gz")
	if err := packageBinaryArchive(src, "linux-amd64", tarGz, "gh-flarebyte"); err != nil {
		t.Fatalf("package tar.gz failed: %v", err)
	}
	f, err := os.Open(tarGz)
	if err != nil {
		t.Fatalf("open tar.gz failed: %v", err)
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("gzip reader failed: %v", err)
	}
	defer func() { _ = gr.Close() }()
	tr := tar.NewReader(gr)
	hdr, err := tr.Next()
	if err != nil || hdr.Name != "gh-flarebyte" {
		t.Fatalf("unexpected tar entry")
	}
	content, _ := io.ReadAll(tr)
	if string(content) != "linux-binary" {
		t.Fatalf("unexpected tar content")
	}

	winSrc := filepath.Join(tmpDir, "gh-flarebyte-windows-amd64.exe")
	_ = os.WriteFile(winSrc, []byte("win-binary"), 0o755)
	zipPath := filepath.Join(tmpDir, "artifact.zip")
	if err := packageBinaryArchive(winSrc, "windows-amd64", zipPath, "gh-flarebyte.exe"); err != nil {
		t.Fatalf("package zip failed: %v", err)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open zip failed: %v", err)
	}
	defer func() { _ = zr.Close() }()
	if len(zr.File) != 1 || zr.File[0].Name != "gh-flarebyte.exe" {
		t.Fatalf("unexpected zip content")
	}
}
