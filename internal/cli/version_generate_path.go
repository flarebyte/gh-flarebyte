// purpose: Validate and atomically publish standalone generated Go metadata.
package cli

import (
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/flarebyte/gh-flarebyte/internal/buildmetadata"
)

func validateGenerationCheckout(git diffGit, destination string, standalone bool) ([]string, error) {
	index, err := git.run("ls-files", "-v", "-z")
	if err != nil {
		return nil, err
	}
	var tracked []string
	for _, entry := range bytes.Split(index, []byte{0}) {
		if len(entry) < 3 {
			continue
		}
		if entry[0] == 'S' || entry[0] >= 'a' && entry[0] <= 'z' {
			return nil, fmt.Errorf("cannot verify hidden worktree changes for %q", entry[2:])
		}
		tracked = append(tracked, string(entry[2:]))
	}
	if contains(tracked, destination) {
		return nil, fmt.Errorf("generated destination %q is tracked", destination)
	}
	state, err := git.state()
	if err != nil {
		return nil, err
	}
	if len(state) != 0 {
		return nil, fmt.Errorf("version generation requires a checkout without tracked changes or untracked files")
	}
	if !standalone {
		return tracked, nil
	}
	if _, err := git.run("check-ignore", "--quiet", "--", destination); err != nil {
		return nil, fmt.Errorf("generated destination %q must be ignored by Git: %w", destination, err)
	}
	// Standalone generation operates on the checkout rather than a snapshot.
	ignored, err := git.run("ls-files", "--others", "--ignored", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	for _, file := range strings.Split(string(ignored), "\x00") {
		if file != "" && file != destination {
			return nil, fmt.Errorf("version generation requires a fresh checkout; ignored file %q may affect the build", file)
		}
	}
	return tracked, nil
}

func goMetadataDestination(root, destination string) (string, error) {
	name := path.Base(destination)
	if !fs.ValidPath(destination) || strings.ContainsAny(destination, "\\:\x00\r\n") ||
		!strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return "", fmt.Errorf("build.versionInfo.path must name a repository-relative Go source file")
	}
	if err := checkMetadataPathComponents(root, destination); err != nil {
		return "", err
	}

	dir := filepath.Join(root, filepath.FromSlash(path.Dir(destination)))
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	packageName := ""
	for _, entry := range entries {
		file := entry.Name()
		if file == name || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") ||
			strings.HasPrefix(file, ".") || strings.HasPrefix(file, "_") {
			continue
		}
		if !entry.Type().IsRegular() {
			return "", fmt.Errorf("cannot infer a Go package from non-regular source %q", file)
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, file), nil, parser.PackageClauseOnly)
		if err != nil {
			return "", err
		}
		if packageName != "" && packageName != parsed.Name.Name {
			return "", fmt.Errorf("multiple Go packages in the metadata destination directory")
		}
		packageName = parsed.Name.Name
	}
	if packageName == "" {
		if destination != defaultGoMetadataPath {
			return "", fmt.Errorf("metadata destination directory must contain an authored Go package")
		}
		packageName = "buildinfo"
	}
	return packageName, nil
}

func checkMetadataPathComponents(root, destination string) error {
	if !fs.ValidPath(destination) || destination == "." || strings.ContainsAny(destination, "\\:\x00\r\n") {
		return fmt.Errorf("invalid repository-relative metadata path %q", destination)
	}
	parts := strings.Split(destination, "/")
	for i, part := range parts {
		if strings.EqualFold(part, ".git") {
			return fmt.Errorf("metadata destination cannot be inside .git")
		}
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(strings.Join(parts[:i+1], "/"))))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		last := i == len(parts)-1
		if (!last && !info.IsDir()) || (last && !info.Mode().IsRegular()) {
			return fmt.Errorf("unsafe metadata destination component %q", part)
		}
	}

	return nil
}

func writeGoMetadata(root, destination, packageName string, data []byte) error {
	if actual, err := goMetadataDestination(root, destination); err != nil {
		return err
	} else if actual != packageName {
		return fmt.Errorf("metadata destination package changed during generation")
	}
	return writeMetadataFile(root, destination, buildmetadata.GoMarker, data)
}

func writeMetadataFile(root, destination, marker string, data []byte) error {
	if runtime.GOOS == "windows" {
		return fmt.Errorf("standalone metadata generation requires a host with atomic file replacement")
	}
	if err := checkMetadataPathComponents(root, destination); err != nil {
		return err
	}
	filename := filepath.Join(root, filepath.FromSlash(destination))
	var previousInfo os.FileInfo
	existing, err := os.Open(filename)
	if err == nil {
		previousInfo, err = existing.Stat()
		if err != nil {
			_ = existing.Close()
			return err
		}
		// Read at most the expected file size, plus one byte to detect longer files.
		previous, readErr := io.ReadAll(io.LimitReader(existing, int64(len(data)+1)))
		closeErr := existing.Close()
		if readErr != nil {
			return readErr
		}
		if closeErr != nil {
			return closeErr
		}
		if !bytes.HasPrefix(previous, []byte(marker)) {
			return fmt.Errorf("refusing to overwrite authored or foreign file %q", destination)
		}
		if bytes.Equal(previous, data) {
			return nil
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".flarebyte-build-info-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Chmod(0o644); err != nil {
		_ = file.Close()
		return err
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	current, err := os.Lstat(filename)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if (previousInfo == nil) != (current == nil) ||
		(previousInfo != nil && (!os.SameFile(previousInfo, current) ||
			previousInfo.Size() != current.Size() || !previousInfo.ModTime().Equal(current.ModTime()))) {
		return fmt.Errorf("metadata destination changed during generation")
	}
	return os.Rename(file.Name(), filename)
}
