// purpose: Isolate verified Go source and publish verified build artifacts.
package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func withinBuildRoot(root, candidate string) bool {
	relative, err := filepath.Rel(root, candidate)
	return err == nil && filepath.IsLocal(relative)
}

func overlapsBuildPath(root, candidate string) bool {
	return withinBuildRoot(strings.ToLower(root), strings.ToLower(candidate))
}

func snapshotBuildSource(generation metadataGeneration, root, output, checksum string) error {
	copySource := func(relative string) error {
		source := filepath.Join(generation.root, relative)
		destination := filepath.Join(root, relative)
		info, err := os.Lstat(source)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			return copyFile(source, destination, info.Mode().Perm()|0o200)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(source)
			if err != nil {
				return err
			}
			resolved, err := filepath.EvalSymlinks(source)
			if err != nil || filepath.IsAbs(link) || !withinBuildRoot(generation.root, resolved) ||
				!withinBuildRoot(root, filepath.Join(filepath.Dir(destination), link)) {
				return fmt.Errorf("source link %q escapes the build snapshot", relative)
			}
			return os.Symlink(link, destination)
		}
		return fmt.Errorf("unsupported source entry %q in generated build", relative)
	}
	if generation.tracked != nil {
		for _, path := range generation.tracked {
			if err := copySource(filepath.FromSlash(path)); err != nil {
				return err
			}
		}
		return nil
	}
	if overlapsBuildPath(generation.root, output) || overlapsBuildPath(generation.root, checksum) {
		return fmt.Errorf("generated builds from a source export require outputs outside the source tree")
	}
	return filepath.WalkDir(generation.root, func(source string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(generation.root, source)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if filepath.ToSlash(relative) == generation.excludeTree {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.ToSlash(relative) == generation.path {
			return nil
		}
		return copySource(relative)
	})
}

// Resolve any existing ancestors even when the leaf has not been created yet.
func physicalBuildPath(path string) (string, error) {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		resolved, err := physicalBuildPath(parent)
		if err != nil {
			return "", err
		}
		return filepath.Join(resolved, filepath.Base(path)), nil
	} else if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func checkBuildOutput(generation metadataGeneration, destinations ...string) error {
	for _, item := range destinations {
		if overlapsBuildPath(item, generation.root) {
			return fmt.Errorf("generated build output %q overlaps the source root", item)
		}
		if overlapsBuildPath(generation.root, item) {
			for _, part := range strings.Split(filepath.ToSlash(item), "/") {
				if strings.EqualFold(part, ".git") {
					return fmt.Errorf("generated build output cannot be inside .git")
				}
			}
		}
		outputInfo, err := os.Stat(item)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		checked := map[string]bool{}
		for _, tracked := range generation.tracked {
			source := filepath.Join(generation.root, filepath.FromSlash(tracked))
			if overlapsBuildPath(item, source) || aliasesSource(outputInfo, source, generation.root, checked) {
				return fmt.Errorf("generated build output %q overlaps tracked source %q", item, tracked)
			}
		}
		generatedPath := filepath.Join(generation.root, filepath.FromSlash(generation.path))
		if overlapsBuildPath(item, generatedPath) || aliasesSource(outputInfo, generatedPath, generation.root, checked) {
			return fmt.Errorf("generated build output %q overlaps the standalone metadata file", item)
		}
	}
	return nil
}

func aliasesSource(output fs.FileInfo, source, root string, checked map[string]bool) bool {
	for output != nil && withinBuildRoot(root, source) && !checked[source] {
		checked[source] = true
		if info, err := os.Stat(source); err == nil && os.SameFile(output, info) {
			return true
		}
		parent := filepath.Dir(source)
		if parent == source {
			break
		}
		source = parent
	}
	return false
}

func reserveVerifiedBuildOutput(generation metadataGeneration, output, checksum string) (string, string, func(), error) {
	output, err := filepath.Abs(output)
	if err != nil {
		return "", "", nil, err
	}
	checksum, err = filepath.Abs(checksum)
	if err != nil {
		return "", "", nil, err
	}
	output, err = physicalBuildPath(output)
	if err != nil {
		return "", "", nil, err
	}
	checksum, err = physicalBuildPath(checksum)
	if err != nil {
		return "", "", nil, err
	}
	if err := checkBuildOutput(generation, output, checksum); err != nil {
		return "", "", nil, err
	}
	if overlapsBuildPath(checksum, output) {
		return "", "", nil, fmt.Errorf("build checksum path cannot contain the output directory")
	}
	if info, err := os.Stat(checksum); err == nil && !info.Mode().IsRegular() {
		return "", "", nil, fmt.Errorf("build checksum destination is not a regular file")
	}
	if generation.tracked == nil && (overlapsBuildPath(generation.root, output) || overlapsBuildPath(generation.root, checksum)) {
		return "", "", nil, fmt.Errorf("generated builds from a source export require outputs outside the source tree")
	}
	outputLock := filepath.Join(output, ".flarebyte-build.lock")
	checksumLock := checksum + ".flarebyte-build.lock"
	if overlapsBuildPath(outputLock, checksum) || overlapsBuildPath(checksumLock, output) {
		return "", "", nil, fmt.Errorf("build output conflicts with a reserved lock path")
	}
	if err := checkBuildOutput(generation, outputLock, checksumLock); err != nil {
		return "", "", nil, err
	}
	releaseOutput, err := lockBuildDestination(outputLock)
	if err != nil {
		return "", "", nil, err
	}
	releaseChecksum, err := lockBuildDestination(checksumLock)
	if err != nil {
		releaseOutput()
		return "", "", nil, err
	}
	return output, checksum, func() {
		releaseChecksum()
		releaseOutput()
	}, nil
}

func lockBuildDestination(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("reserve generated build output %q: %w", path, err)
	}
	return func() {
		_ = file.Close()
		_ = os.Remove(path)
	}, nil
}

func publishVerifiedArtifacts(generation metadataGeneration, artifacts []string, stagedDir, stagedChecksum, output, checksum string) error {
	type outputFile struct{ source, destination string }
	files := make([]outputFile, 0, len(artifacts)+1)
	for _, artifact := range artifacts {
		relative, err := filepath.Rel(stagedDir, artifact)
		if err != nil || !filepath.IsLocal(relative) {
			return fmt.Errorf("unexpected generated artifact path %q", artifact)
		}
		final := filepath.Join(output, relative)
		physical, err := physicalBuildPath(final)
		if err != nil || physical != final {
			return fmt.Errorf("unsafe generated artifact destination %q", final)
		}
		if overlapsBuildPath(final, checksum) || overlapsBuildPath(checksum, final) {
			return fmt.Errorf("build.checksumFile conflicts with a build artifact")
		}
		if info, err := os.Lstat(final); err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("build artifact destination %q is not a regular file", final)
		}
		files = append(files, outputFile{artifact, final})
	}
	if err := checkBuildOutput(generation, output, checksum); err != nil {
		return err
	}
	files = append(files, outputFile{stagedChecksum, checksum})
	for _, file := range files {
		mode, err := os.Stat(file.source)
		if err != nil {
			return err
		}
		if err := replaceBuildOutput(file.source, file.destination, mode.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func replaceBuildOutput(source, destination string, mode fs.FileMode) error {
	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".flarebyte-verified-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := copyFile(source, tmp.Name(), mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), destination)
}
