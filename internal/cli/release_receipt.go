// purpose: Bind verified release assets to their source identity and content digests.
package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type releaseReceipt struct {
	Version string                `json:"version"`
	Commit  string                `json:"commit"`
	Tag     string                `json:"tag"`
	Date    string                `json:"date"`
	Assets  []releaseReceiptAsset `json:"assets"`
}

type releaseReceiptAsset struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// makeReleaseReceipt records the exact supplied files under an isolated payload root.
func makeReleaseReceipt(root string, identity releaseReceipt, paths []string) (releaseReceipt, error) {
	identity.Assets = nil
	seen, basenames := map[string]bool{}, map[string]bool{}
	for _, name := range paths {
		if !filepath.IsLocal(name) || filepath.ToSlash(name) != name || strings.ContainsAny(name, "\\\x00\r\n") {
			return releaseReceipt{}, fmt.Errorf("unsafe release asset path %q", name)
		}
		if seen[name] || basenames[filepath.Base(name)] {
			return releaseReceipt{}, fmt.Errorf("duplicate release asset %q", name)
		}
		seen[name], basenames[filepath.Base(name)] = true, true
		filePath := filepath.Join(root, filepath.FromSlash(name))
		current := root
		for _, part := range strings.Split(name, "/") {
			current = filepath.Join(current, part)
			info, err := os.Lstat(current)
			if err != nil {
				return releaseReceipt{}, err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return releaseReceipt{}, fmt.Errorf("symlink in release asset %q", name)
			}
		}
		info, err := os.Stat(filePath)
		if err != nil || !info.Mode().IsRegular() {
			return releaseReceipt{}, fmt.Errorf("release asset %q is not a regular file", name)
		}
		file, err := os.Open(filePath)
		if err != nil {
			return releaseReceipt{}, err
		}
		digest := sha256.New()
		_, readErr := io.Copy(digest, file)
		closeErr := file.Close()
		if readErr != nil {
			return releaseReceipt{}, readErr
		}
		if closeErr != nil {
			return releaseReceipt{}, closeErr
		}
		identity.Assets = append(identity.Assets, releaseReceiptAsset{Path: name, SHA256: hex.EncodeToString(digest.Sum(nil))})
	}
	if len(identity.Assets) == 0 {
		return releaseReceipt{}, fmt.Errorf("release receipt requires at least one asset")
	}
	sort.Slice(identity.Assets, func(i, j int) bool { return identity.Assets[i].Path < identity.Assets[j].Path })
	return identity, nil
}

func encodeReleaseReceipt(receipt releaseReceipt) ([]byte, error) {
	return json.Marshal(receipt)
}

// verifyReleaseReceipt checks identity, trusted receipt digest, and exact payload membership.
func verifyReleaseReceipt(root string, encoded []byte, expectedDigest string, expected releaseReceipt) ([]string, error) {
	digest := sha256.Sum256(encoded)
	if hex.EncodeToString(digest[:]) != expectedDigest {
		return nil, fmt.Errorf("release receipt digest mismatch")
	}
	var receipt releaseReceipt
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&receipt); err != nil {
		return nil, fmt.Errorf("invalid release receipt: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing release receipt data")
	}
	if receipt.Version != expected.Version || receipt.Commit != expected.Commit ||
		receipt.Tag != expected.Tag || receipt.Date != expected.Date {
		return nil, fmt.Errorf("release receipt identity mismatch")
	}
	paths := make([]string, 0, len(receipt.Assets))
	for _, asset := range receipt.Assets {
		paths = append(paths, asset.Path)
	}
	actual, err := makeReleaseReceipt(root, expected, paths)
	if err != nil {
		return nil, err
	}
	canonical, err := encodeReleaseReceipt(actual)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(canonical, encoded) {
		return nil, fmt.Errorf("release asset digest mismatch or noncanonical receipt")
	}
	expectedPaths := make(map[string]bool, len(paths))
	for _, name := range paths {
		expectedPaths[name] = true
	}
	err = filepath.WalkDir(root, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if name == root {
			if !entry.IsDir() {
				return fmt.Errorf("release payload root must be a directory")
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, name)
		if err != nil || !expectedPaths[filepath.ToSlash(relative)] {
			return fmt.Errorf("unexpected release payload entry %q", name)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return paths, nil
}
