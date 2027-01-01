// purpose: Verify diff metadata enrichment, output formats, and YAML validation.
package cli

import (
	"bytes"
	"os"
	"reflect"
	"testing"

	"encoding/json"
	"go.yaml.in/yaml/v3"
)

func TestDiffThothEnrichmentAndFormats(t *testing.T) {
	diffFixture(t)
	diffTestWrite(t, "thoth-meta/go/a.txt.thoth.yaml", "locator: a.txt\nmeta:\n  purpose: Original purpose\n  responsibilities: |\n    One\n    Two\n")
	diffTestGit(t, "add", ".")
	diffTestGit(t, "commit", "-m", "metadata")
	// Removed metadata remains available from the baseline.
	if err := os.Remove("thoth-meta/go/a.txt.thoth.yaml"); err != nil {
		t.Fatal(err)
	}
	diffTestWrite(t, "a.txt", "changed\n")
	report := diffCollect(t, "head", 10)
	_, d := diffFind(t, report, "a.txt")
	if len(d.Metadata) != 1 || d.Metadata[0].Provenance != "baseline" || d.Metadata[0].Document["locator"] != "a.txt" {
		t.Fatalf("%+v", d.Metadata)
	}
	diffTestWrite(t, "thoth-meta/custom/second.thoth.yaml", "locator: ./a.txt\nmeta:\n  purpose: Current purpose\n")
	diffTestWrite(t, "thoth-meta/custom/first.thoth.yaml", "locator: a.txt\nmeta:\n  language: text\n")
	diffTestWrite(t, "thoth-meta/broken.thoth.yaml", "locator: [bad\n")
	diffTestWrite(t, "thoth-meta/escape.thoth.yaml", "locator: ../outside\n")
	report = diffCollect(t, "head", 10)
	_, d = diffFind(t, report, "a.txt")
	if len(d.Metadata) != 2 || d.Metadata[0].Source != "thoth-meta/custom/first.thoth.yaml" || len(report.Warnings) != 2 {
		t.Fatalf("%+v %v", d.Metadata, report.Warnings)
	}
	var jsonDoc, yamlDoc any
	data, err := renderDiff(report, "json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &jsonDoc); err != nil {
		t.Fatal(err)
	}
	data, err = renderDiff(report, "yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err = yaml.Unmarshal(data, &yamlDoc); err != nil {
		t.Fatal(err)
	}
	// Normalize YAML numbers to JSON numbers before comparing.
	normalized, err := json.Marshal(yamlDoc)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(normalized, &yamlDoc); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(jsonDoc, yamlDoc) {
		t.Fatalf("format models differ\n%s", data)
	}
	markdown, err := renderDiff(report, "markdown")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(markdown, []byte("4 days ago")) || !bytes.Contains(markdown, []byte("Current purpose")) {
		t.Fatal(string(markdown))
	}
}

func TestDiffMetadataRejectsUnsafeYAML(t *testing.T) {
	for _, data := range []string{"locator: a\nmeta: !custom tag\n", "locator: &path a\nmeta: *path\n", "locator: a\n---\nlocator: b\n", "locator: /outside\n", "locator: a\nmeta:\n  2: value\n"} {
		if _, _, err := parseDiffMetadata([]byte(data)); err == nil {
			t.Fatalf("accepted %q", data)
		}
	}
}
