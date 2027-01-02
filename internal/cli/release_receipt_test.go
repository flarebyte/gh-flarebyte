package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseReceiptDeterministicAndSafe(t *testing.T) {
	root := t.TempDir()
	diffTestWrite(t, filepath.Join(root, "linux", "binary"), "verified executable")
	diffTestWrite(t, filepath.Join(root, "checksums.txt"), "checksum")
	identity := releaseReceipt{Version: "1.2.3", Commit: strings.Repeat("a", 40), Tag: "v1.2.3", Date: "2027-01-01T00:00:00Z"}
	first, err := makeReleaseReceipt(root, identity, []string{"linux/binary", "checksums.txt"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := makeReleaseReceipt(root, identity, []string{"checksums.txt", "linux/binary"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := encodeReleaseReceipt(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := encodeReleaseReceipt(second)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("receipt is not deterministic: %v", err)
	}
	digest := sha256.Sum256(a)
	trusted := hex.EncodeToString(digest[:])
	if _, err := verifyReleaseReceipt(root, a, trusted, identity); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyReleaseReceipt(root, a, strings.Repeat("0", 64), identity); err == nil {
		t.Fatal("accepted incorrect receipt digest")
	}
	wrong := identity
	wrong.Commit = strings.Repeat("b", 40)
	if _, err := verifyReleaseReceipt(root, a, trusted, wrong); err == nil {
		t.Fatal("accepted incorrect identity")
	}
	diffTestWrite(t, filepath.Join(root, "extra"), "unexpected")
	if _, err := verifyReleaseReceipt(root, a, trusted, identity); err == nil {
		t.Fatal("accepted an extra payload file")
	}
	if err := os.Remove(filepath.Join(root, "extra")); err != nil {
		t.Fatal(err)
	}
	diffTestWrite(t, filepath.Join(root, "linux", "binary"), "tampered")
	if _, err := verifyReleaseReceipt(root, a, trusted, identity); err == nil {
		t.Fatal("accepted changed artifact")
	}
	for _, paths := range [][]string{nil, {"../outside"}, {"/absolute"}, {"linux/binary", "linux/binary"}} {
		if _, err := makeReleaseReceipt(root, identity, paths); err == nil {
			t.Fatalf("accepted unsafe paths %v", paths)
		}
	}
	if err := os.Symlink("linux/binary", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := makeReleaseReceipt(root, identity, []string{"alias"}); err == nil {
		t.Fatal("accepted symlink")
	}
}
