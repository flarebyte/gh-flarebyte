// purpose: Check compiled Go binaries for their exact generated release record.
package buildmetadata

import (
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
)

func VerifyGoBinary(path string, expected Record) error {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read executable build information: %w", err)
	}
	settings := map[string]string{}
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	if expected.Target.OS == nil || expected.Target.Arch == nil {
		return fmt.Errorf("expected a concrete Go executable target")
	}
	if settings["GOOS"] != *expected.Target.OS || settings["GOARCH"] != *expected.Target.Arch {
		return fmt.Errorf("executable target %s-%s differs from expected %s-%s",
			settings["GOOS"], settings["GOARCH"], *expected.Target.OS, *expected.Target.Arch)
	}
	binary, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	record, err := json.Marshal(expected)
	if err != nil {
		return err
	}
	found := false
	for {
		_, remaining, ok := bytes.Cut(binary, []byte(goRecordStart))
		if !ok {
			break
		}
		// A program can also contain the verifier's unframed marker literal.
		if !bytes.HasPrefix(remaining, []byte(`{"version":`)) {
			binary = remaining
			continue
		}
		value, _, ok := bytes.Cut(remaining, []byte(goRecordEnd))
		if !ok || !bytes.Equal(value, record) {
			return fmt.Errorf("executable contains a mismatched build metadata record")
		}
		found = true
		binary = remaining[len(value)+len(goRecordEnd):]
	}
	if !found {
		return fmt.Errorf("executable does not retain generated metadata; wire generatedBuildInfo into the public version API")
	}
	return nil
}
