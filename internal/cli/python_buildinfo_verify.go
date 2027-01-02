// purpose: Verify fresh Python package metadata without extracting or importing artifacts.
package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/mail"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const maxPackageMetadata = 1 << 20

var pythonNameSeparator = regexp.MustCompile(`[-_.]+`)

func normalizedPythonName(name string) string {
	return pythonNameSeparator.ReplaceAllString(strings.ToLower(name), "_")
}

func stagePythonMetadataArtifact(built, fresh string, project pythonMetadataProject, kind string, expected []byte) (string, error) {
	stem := normalizedPythonName(project.name) + "-" + project.version
	filename := stem + ".tar.gz"
	if kind == "wheel" {
		filename = stem + "-py3-none-any.whl"
	}
	entries, err := os.ReadDir(built)
	if err != nil {
		return "", err
	}
	name := filepath.Join(built, filename)
	var found bool
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".whl") && !strings.HasSuffix(entry.Name(), ".tar.gz") {
			continue
		}
		if entry.Name() != filename || !entry.Type().IsRegular() {
			return "", fmt.Errorf("expected only the regular Python %s artifact %q, found %q", kind, filename, entry.Name())
		}
		found = true
	}
	if !found {
		return "", fmt.Errorf("Python %s artifact %q is missing", kind, filename)
	}

	module := project.modulePath
	var metadata map[string][]byte
	if kind == "wheel" {
		module = strings.TrimPrefix(module, "src/")
		metadata, err = readWheelMetadata(name, module, stem+".dist-info/METADATA", stem+".dist-info/WHEEL")
	} else {
		module = stem + "/" + module
		metadata, err = readSDistMetadata(name, module, stem+"/PKG-INFO")
	}
	if err != nil {
		return "", err
	}
	if !bytes.Equal(metadata[module], expected) {
		return "", fmt.Errorf("generated Python metadata does not match the expected %s record", kind)
	}
	distMetadata := metadata[stem+"/PKG-INFO"]
	if kind == "wheel" {
		distMetadata = metadata[stem+".dist-info/METADATA"]
		header, err := readPythonHeaders(metadata[stem+".dist-info/WHEEL"])
		if err != nil {
			return "", err
		}
		if !onePythonHeader(header, "Root-Is-Purelib", "true") || !onePythonHeader(header, "Tag", "py3-none-any") {
			return "", fmt.Errorf("wheel must declare pure py3-none-any compatibility")
		}
	}
	header, err := readPythonHeaders(distMetadata)
	if err != nil {
		return "", err
	}
	names := header["Name"]
	if len(names) != 1 || normalizedPythonName(names[0]) != normalizedPythonName(project.name) || !onePythonHeader(header, "Version", project.version) {
		return "", fmt.Errorf("Python distribution name or version does not match the project")
	}
	destination := filepath.Join(fresh, filename)
	return destination, copyFile(name, destination, 0o644)
}

func readPythonHeaders(data []byte) (mail.Header, error) {
	message, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid Python distribution metadata: %w", err)
	}
	return message.Header, nil
}

func onePythonHeader(header mail.Header, name, value string) bool {
	values := header[name]
	return len(values) == 1 && values[0] == value
}

func expectedPackageMetadata(paths []string) map[string][]byte {
	metadata := make(map[string][]byte, len(paths))
	for _, path := range paths {
		metadata[path] = nil
	}
	return metadata
}

func savePackageMetadata(metadata map[string][]byte, path string, size int64, reader io.Reader) error {
	if metadata[path] != nil {
		return fmt.Errorf("duplicate Python package member %q", path)
	}
	if size < 0 || size > maxPackageMetadata {
		return fmt.Errorf("Python package member %q exceeds metadata size limit", path)
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxPackageMetadata+1))
	if err != nil {
		return err
	}
	if int64(len(data)) != size {
		return fmt.Errorf("invalid size for Python package member %q", path)
	}
	metadata[path] = data
	return nil
}

func requirePackageMetadata(metadata map[string][]byte, paths []string) (map[string][]byte, error) {
	for _, path := range paths {
		if metadata[path] == nil {
			return nil, fmt.Errorf("Python package is missing required member %q", path)
		}
	}
	return metadata, nil
}

func readWheelMetadata(filename string, paths ...string) (map[string][]byte, error) {
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return nil, err
	}
	defer archive.Close()
	metadata := expectedPackageMetadata(paths)
	for _, entry := range archive.File {
		name := strings.TrimSuffix(entry.Name, "/")
		if !safePackageMember(name) {
			return nil, fmt.Errorf("unsafe wheel member %q", entry.Name)
		}
		installed := name
		parts := strings.SplitN(name, "/", 3)
		if len(parts) == 3 && strings.HasSuffix(strings.ToLower(parts[0]), ".data") &&
			(strings.EqualFold(parts[1], "purelib") || strings.EqualFold(parts[1], "platlib")) {
			installed = parts[2]
		}
		for _, protected := range paths {
			if strings.EqualFold(installed, protected) && entry.Name != protected {
				return nil, fmt.Errorf("wheel member %q aliases protected install path %q", entry.Name, protected)
			}
		}
		if _, expected := metadata[entry.Name]; !expected {
			continue
		}
		if !entry.Mode().IsRegular() || entry.UncompressedSize64 > maxPackageMetadata {
			return nil, fmt.Errorf("invalid wheel member %q", entry.Name)
		}
		reader, err := entry.Open()
		if err != nil {
			return nil, err
		}
		err = savePackageMetadata(metadata, entry.Name, int64(entry.UncompressedSize64), reader)
		_ = reader.Close()
		if err != nil {
			return nil, err
		}
	}
	return requirePackageMetadata(metadata, paths)
}

func safePackageMember(name string) bool {
	return name != "." && name != "" && !strings.ContainsAny(name, "\\:\x00") &&
		!strings.HasPrefix(name, "/") && path.Clean(name) == name &&
		name != ".." && !strings.HasPrefix(name, "../")
}

func readSDistMetadata(filename string, paths ...string) (map[string][]byte, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	payload, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer payload.Close()
	archive := tar.NewReader(payload)
	metadata := expectedPackageMetadata(paths)
	for {
		entry, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		name := strings.TrimSuffix(entry.Name, "/")
		if !safePackageMember(name) {
			return nil, fmt.Errorf("unsafe source distribution member %q", entry.Name)
		}
		for _, protected := range paths {
			if strings.EqualFold(name, protected) && entry.Name != protected ||
				entry.Typeflag != tar.TypeDir && strings.HasPrefix(strings.ToLower(protected), strings.ToLower(name)+"/") {
				return nil, fmt.Errorf("source distribution member %q aliases protected path %q", entry.Name, protected)
			}
		}
		if _, expected := metadata[entry.Name]; !expected {
			continue
		}
		if entry.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("invalid source distribution member %q", entry.Name)
		}
		if err := savePackageMetadata(metadata, entry.Name, entry.Size, archive); err != nil {
			return nil, err
		}
	}
	return requirePackageMetadata(metadata, paths)
}
