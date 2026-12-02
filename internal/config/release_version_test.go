package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadReleaseVersion(t *testing.T) {
	base, err := os.ReadFile("testdata/valid.cue")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, fields, version, source, wantError string
	}{
		{name: "literal", fields: `version: "1.2.3-rc.1+build"`, version: "1.2.3-rc.1+build"},
		{name: "file source", fields: `versionSource: "main.project.yaml"`, source: "main.project.yaml"},
		{name: "comment ignored", fields: "// versionSource: \"ignored.yaml\"\n version: \"1.2.3\"", version: "1.2.3"},
		{name: "both", fields: `version: "1.2.3", versionSource: "main.project.yaml"`, wantError: "set exactly one"},
		{name: "neither", wantError: "set exactly one"},
		{name: "invalid version", fields: `version: "v1.2.3"`, wantError: "semantic version required"},
		{name: "empty source with version", fields: `version: "1.2.3", versionSource: ""`, wantError: "release.versionSource must be"},
		{name: "wrong type", fields: `version: true`, wantError: "release.version must be"},
		{name: "expression", fields: `version: "1.2.3" + "-rc.1"`, wantError: "release.version must be"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), DefaultPath)
			cue := strings.Replace(string(base), `versionSource:    "main.project.yaml"`, test.fields, 1)
			if err := os.WriteFile(path, []byte(cue), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("expected %q, got %v", test.wantError, err)
				}
				return
			}
			if err != nil || cfg.Release.Version != test.version || cfg.Release.VersionSource != test.source {
				t.Fatalf("unexpected release config %+v: %v", cfg.Release, err)
			}
		})
	}
}
