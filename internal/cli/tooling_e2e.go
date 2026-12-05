// purpose: Run independent end-to-end suites and render their structured test results.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/flarebyte/gh-flarebyte/internal/config"
)

const pythonE2ERunner = `import io
import json
import sys
import unittest

class ReportingResult(unittest.TextTestResult):
    def __init__(self, *args):
        super().__init__(*args)
        self.events = []
        self.active = None

    def startTest(self, test):
        super().startTest(test)
        self.active = {"test": test.id(), "action": "pass"}
        self.events.append(self.active)

    def stopTest(self, test):
        super().stopTest(test)
        self.active = None

    def record(self, test, action):
        name = test.id()
        if self.active is not None and self.active["test"] == name:
            if self.active["action"] != "fail":
                self.active["action"] = action
        else:
            self.events.append({"test": name, "action": action})

    def addFailure(self, test, err):
        super().addFailure(test, err)
        self.record(test, "fail")

    def addError(self, test, err):
        super().addError(test, err)
        self.record(test, "fail")

    def addSkip(self, test, reason):
        super().addSkip(test, reason)
        # A skipped subtest does not skip the containing test.
        if self.active is None or test.id() == self.active["test"]:
            self.record(test, "skip")

    def addExpectedFailure(self, test, err):
        super().addExpectedFailure(test, err)
        self.record(test, "skip")

    def addUnexpectedSuccess(self, test):
        super().addUnexpectedSuccess(test)
        self.record(test, "fail")

    def addSubTest(self, test, subtest, err):
        super().addSubTest(test, subtest, err)
        if err is not None:
            self.record(test, "fail")

suite = unittest.defaultTestLoader.discover(sys.argv[1], pattern="test_*.py")
diagnostics = io.StringIO()
result = unittest.TextTestRunner(
    stream=diagnostics, verbosity=0, resultclass=ReportingResult
).run(suite)
with open(sys.argv[2], "w", encoding="utf-8") as report:
    json.dump(result.events, report)
if not result.wasSuccessful():
    sys.stderr.write(diagnostics.getvalue())
    sys.exit(1)
`

func runE2E(cfg config.Config, runtime, repo, root, depRoot string, env []string, stdout, stderr io.Writer) Result {
	start := time.Now()
	dir, err := os.MkdirTemp("", "gh-flarebyte-e2e-")
	if err != nil {
		printDevSummary(stderr, cfg, devSummary{Kind: "test", Status: "FAIL", Duration: time.Since(start), Details: err.Error()})
		return Result{ExitCode: ExitFailure, Err: err}
	}
	defer func() { _ = os.RemoveAll(dir) }()

	reportPath := filepath.Join(dir, "unittest.json")
	command := []string{"-c", pythonE2ERunner, root, reportPath}
	if runtime == "bun" {
		reportPath = filepath.Join(dir, "junit.xml")
		// ./ prevents Bun interpreting the folder as a test-name filter.
		rel, _ := filepath.Rel(repo, root)
		command = []string{"--no-install", "test", "./" + filepath.ToSlash(rel), "--reporter=junit", "--reporter-outfile=" + reportPath}
	}
	out, diagnostics, runErr := executeTooling(runtime, depRoot, repo, command, env)
	report, reportErr := readE2EReport(runtime, reportPath)
	if reportErr == nil && cfg.DevOutput.Style == "per_test" {
		printPerTestEvents(stdout, cfg, report.Events, false)
	}
	duration := time.Since(start)
	if runErr == nil && reportErr == nil && report.Tests > 0 && report.Failed == 0 {
		printDevSummary(stdout, cfg, devSummary{Kind: "test", Status: "PASS", Duration: duration, Details: formatGoTestDetails(report.Tests, report.Failed, report.Skipped, "PASS")})
		return Result{ExitCode: ExitOK}
	}

	if runErr != nil {
		err = fmt.Errorf("e2e failed: %w", runErr)
	} else if reportErr != nil {
		err = reportErr
	} else if report.Tests == 0 {
		err = fmt.Errorf("no e2e tests found")
	} else {
		err = fmt.Errorf("e2e suite reported failed tests")
	}
	details := strings.TrimSpace(strings.Join([]string{
		formatGoTestDetails(report.Tests, report.Failed, report.Skipped, "FAIL"),
		err.Error(), strings.TrimSpace(out), strings.TrimSpace(diagnostics),
	}, "\n"))
	printDevSummary(stderr, cfg, devSummary{Kind: "test", Status: "FAIL", Duration: duration, Details: details})
	return Result{ExitCode: toolingExitCode(runErr), Err: err}
}

func readE2EReport(runtime, path string) (goTestReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return goTestReport{}, fmt.Errorf("e2e %s report missing: %w", runtime, err)
	}
	if runtime == "bun" {
		return parseTypeScriptTests(data)
	}

	var report goTestReport
	if err := json.Unmarshal(data, &report.Events); err != nil {
		return goTestReport{}, fmt.Errorf("invalid unittest report: %w", err)
	}
	for _, event := range report.Events {
		if event.Test == "" {
			return goTestReport{}, fmt.Errorf("unittest report contains an unnamed test")
		}
		switch event.Action {
		case "pass":
		case "fail":
			report.Failed++
		case "skip":
			report.Skipped++
		default:
			return goTestReport{}, fmt.Errorf("unittest report contains invalid test status %q", event.Action)
		}
		report.Tests++
	}
	return report, nil
}
