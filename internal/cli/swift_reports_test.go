// purpose: Verify Swift test report parsing and coverage scope.
package cli

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"path/filepath"
)

func TestSwiftTestReports(t *testing.T) {
	report, err := parseSwiftTests(swiftXCTest, swiftEvents)
	if err != nil || report.Tests != 4 || report.Skipped != 2 {
		t.Fatalf("%+v %v", report, err)
	}
	failed := strings.Replace(swiftEvents, `{"version":0,"kind":"event","payload":{"kind":"testEnded"`, `{"version":0,"kind":"event","payload":{"kind":"issueRecorded","testID":"Module.modernAdds()","issue":{"isKnown":false}}}`+"\n"+`{"version":0,"kind":"event","payload":{"kind":"testEnded"`, 1)
	report, err = parseSwiftTests(swiftXCTest, failed)
	if err != nil || report.Failed != 1 {
		t.Fatalf("%+v %v", report, err)
	}
	known := strings.Replace(failed, `"isKnown":false`, `"isKnown":true`, 1)
	report, err = parseSwiftTests(swiftXCTest, known)
	if err != nil || report.Failed != 0 {
		t.Fatalf("%+v %v", report, err)
	}
	for _, stream := range []string{"", "not json", strings.Replace(swiftEvents, `"version":0`, `"version":1`, 1), strings.Replace(swiftEvents, `"runEnded"`, `"unknown"`, 1), strings.Replace(swiftEvents, `"testEnded"`, `"unknown"`, 1)} {
		if _, err := parseSwiftTests(swiftXCTest, stream); err == nil {
			t.Fatalf("accepted incomplete %s", stream)
		}
	}
	if _, err := parseSwiftTests(strings.Replace(swiftXCTest, "Executed 2", "Executed 3", 1), swiftEvents); err == nil {
		t.Fatal("accepted mismatched XCTest totals")
	}
	linux := "Test Case 'MathTests.testAdds' passed (0.001 seconds).\nExecuted 1 test, with 0 failures (0 unexpected) in 0.001 seconds\n"
	if _, err := parseSwiftTests(linux, swiftEvents); err != nil {
		t.Fatal(err)
	}
}

func TestSwiftCoverageScopeAndPolicy(t *testing.T) {
	project := setupSwift(t, "library")
	stubSwift(t, project)
	allowed, err := swiftSourceFiles(project, true)
	if err != nil {
		t.Fatal(err)
	}
	data := fmt.Sprintf(`{"type":"llvm.coverage.json.export","data":[{"files":[{"filename":%q,"summary":{"lines":{"count":10,"covered":7}}},{"filename":%q,"summary":{"lines":{"count":1000,"covered":0}}}]}]}`, filepath.Join(project.Path, "Sources/Math/Math.swift"), filepath.Join(project.Path, "Tests/MathTests/Tests.swift"))
	percent, details, err := parseSwiftCoverage([]byte(data), allowed)
	if err != nil || percent != 70 || len(details) != 1 {
		t.Fatalf("%v %v %v", percent, details, err)
	}
	for _, body := range []string{`{}`, `not json`, strings.Replace(data, `"covered":7`, `"covered":11`, 1)} {
		if _, _, err := parseSwiftCoverage([]byte(body), allowed); err == nil {
			t.Fatal(body)
		}
	}
	var out, diag bytes.Buffer
	if result := Run([]string{"cov", "--min", "80"}, &out, &diag); result.ExitCode != 1 || !strings.Contains(diag.String(), "coverage below minimum") {
		t.Fatalf("%+v %s", result, diag.String())
	}
	out.Reset()
	diag.Reset()
	if result := Run([]string{"cov", "--min", "0", "--failed-only"}, &out, &diag); result.ExitCode != 0 || out.Len() != 0 {
		t.Fatalf("%+v %s %s", result, out.String(), diag.String())
	}
}

func TestSwiftWeightedCoverage(t *testing.T) {
	project := setupSwift(t, "library")
	second := filepath.Join(project.Path, "Sources/Math/Second.swift")
	if err := os.WriteFile(second, []byte("public func second() {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	project.Targets[0].Sources = append(project.Targets[0].Sources, "Second.swift")
	allowed, err := swiftSourceFiles(project, true)
	if err != nil {
		t.Fatal(err)
	}
	data := fmt.Sprintf(`{"type":"llvm.coverage.json.export","data":[{"files":[{"filename":%q,"summary":{"lines":{"count":10,"covered":5}}},{"filename":%q,"summary":{"lines":{"count":2,"covered":1}}}]}]}`, filepath.Join(project.Path, "Sources/Math/Math.swift"), second)
	percent, details, err := parseSwiftCoverage([]byte(data), allowed)
	if err != nil || percent != 50 || len(details) != 2 {
		t.Fatalf("%v %v %v", percent, details, err)
	}
	// Unequal file coverage must be weighted by source lines, rather than averaging percentages.
	data = strings.Replace(data, `"count":2,"covered":1`, `"count":2,"covered":2`, 1)
	percent, _, err = parseSwiftCoverage([]byte(data), allowed)
	if err != nil || percent < 58.33 || percent > 58.34 {
		t.Fatalf("%v %v", percent, err)
	}
}
