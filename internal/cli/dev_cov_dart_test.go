// purpose: Verify Dart coverage thresholds, report scoping, and LCOV generation and recovery.
package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCovDartFailsBelowThreshold(t *testing.T) {
	setupDartCoverageCommand(t, "SF:lib/a.dart\nLF:10\nLH:7\nend_of_record\n")
	var out bytes.Buffer
	var errOut bytes.Buffer
	res := Run([]string{"cov"}, &out, &errOut)
	if res.ExitCode != ExitFailure {
		t.Fatalf("expected failure, got %d stderr=%s", res.ExitCode, errOut.String())
	}
	if !strings.Contains(errOut.String(), "COV FAIL") || !strings.Contains(errOut.String(), "total=70.00% min=90.00%") {
		t.Fatalf("unexpected stderr: %s", errOut.String())
	}
}

func TestRunCovDartMinFlagOverridesConfigThreshold(t *testing.T) {
	setupDartCoverageCommand(t, "SF:lib/a.dart\nLF:10\nLH:7\nend_of_record\n")
	var out bytes.Buffer
	var errOut bytes.Buffer
	res := Run([]string{"cov", "--min", "70"}, &out, &errOut)
	if res.ExitCode != ExitOK {
		t.Fatalf("expected success, got %d stderr=%s", res.ExitCode, errOut.String())
	}
	if !strings.Contains(out.String(), "min=70.00%") || !strings.Contains(out.String(), "total=70.00%") {
		t.Fatalf("unexpected stdout: %s", out.String())
	}
}

func TestRunCovDartPerTestStyleOutput(t *testing.T) {
	setupDartCoverageWorkdir(t, perTestStyleConfig())
	stubDartCoverage(t, dartCoverageRecord("lib/a.dart", 10, 10)+dartCoverageRecord("lib/b.dart", 10, 0))
	output := runSuccessfulCoverage(t)
	if !strings.Contains(output, "✓ lib/a.dart 100.0%") || !strings.Contains(output, "✗ lib/b.dart 0.0%") {
		t.Fatalf("unexpected per-test output: %s", output)
	}
}

func TestRunCovDartIgnoresPubCacheEntries(t *testing.T) {
	setupDartCoverageWorkdir(t, perTestStyleConfig())
	cachePath := filepath.Join(t.TempDir(), ".pub-cache", "hosted", "pub.dev", "test_core-0.6.12", "lib", "src", "scaffolding.dart")
	stubDartCoverage(t, dartCoverageRecord(filepath.ToSlash(cachePath), 10, 2)+dartCoverageRecord("lib/a.dart", 10, 10))
	output := runSuccessfulCoverage(t)
	if strings.Contains(output, ".pub-cache") {
		t.Fatalf("expected pub-cache entries filtered out, got: %s", output)
	}
	if !strings.Contains(output, "total=100.00%") {
		t.Fatalf("expected total based on project files only, got: %s", output)
	}
}

func TestRunCovDartUsesRelativePathsAndScopesToCurrentDir(t *testing.T) {
	setupDartCoverageWorkdir(t, perTestStyleConfig())
	cwdPath, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd failed: %v", err)
	}
	stubDartCoverage(t, dartCoverageRecord(filepath.Join(cwdPath, "lib", "src", "client", "rest_requests.dart"), 10, 3)+dartCoverageRecord("/tmp/outside.dart", 10, 10))
	output := runSuccessfulCoverage(t)
	if !strings.Contains(output, "lib/src/client/rest_requests.dart 30.0%") {
		t.Fatalf("expected relative local path in output, got: %s", output)
	}
	if strings.Contains(output, cwdPath) || strings.Contains(output, "/tmp/outside.dart") {
		t.Fatalf("expected absolute/outside paths filtered, got: %s", output)
	}
	if !strings.Contains(output, "total=30.00%") {
		t.Fatalf("expected total scoped to current dir only, got: %s", output)
	}
}

func TestRunCovDartGeneratesLCOVWhenMissing(t *testing.T) {
	setupDartCoverageWorkdir(t, setupCoverageConfig())
	oldRun := runCommandCapture
	t.Cleanup(func() { runCommandCapture = oldRun })
	runCommandCapture = func(name string, args []string, env []string) (string, string, error) {
		if name != "dart" {
			return "", "", nil
		}
		if len(args) >= 3 && args[0] == "test" && args[1] == "--coverage" {
			return "", "", nil
		}
		if len(args) >= 4 && args[0] == "pub" && args[1] == "global" && args[2] == "run" && args[3] == "coverage:format_coverage" {
			lcov := dartCoverageRecord("lib/a.dart", 10, 10)
			if err := writeDartCoverageFixture(lcov); err != nil {
				return "", "", err
			}
		}
		return "", "", nil
	}
	output := runSuccessfulCoverage(t)
	if !strings.Contains(output, "COV PASS") {
		t.Fatalf("expected pass summary, got: %s", output)
	}
}

func TestRunCovDartReactivatesCoverageToolWhenGlobalRunDepsDrift(t *testing.T) {
	setupDartCoverageWorkdir(t, setupCoverageConfig())
	oldRun := runCommandCapture
	t.Cleanup(func() { runCommandCapture = oldRun })
	formatAttempts := 0
	activateCalled := false
	runCommandCapture = func(name string, args []string, env []string) (string, string, error) {
		if name != "dart" {
			return "", "", nil
		}
		if len(args) >= 3 && args[0] == "test" && args[1] == "--coverage" {
			return "", "", nil
		}
		if len(args) >= 4 && args[0] == "pub" && args[1] == "global" && args[2] == "run" && args[3] == "coverage:format_coverage" {
			formatAttempts++
			if formatAttempts == 1 {
				return "", "The current activation of `coverage` cannot resolve to the same set of dependencies.", fmt.Errorf("boom")
			}
			lcov := dartCoverageRecord("lib/a.dart", 10, 10)
			if err := writeDartCoverageFixture(lcov); err != nil {
				return "", "", err
			}
			return "", "", nil
		}
		if len(args) >= 4 && args[0] == "pub" && args[1] == "global" && args[2] == "activate" && args[3] == "coverage" {
			activateCalled = true
			return "", "", nil
		}
		return "", "", nil
	}
	runSuccessfulCoverage(t)
	if !activateCalled {
		t.Fatalf("expected coverage activation to be called")
	}
	if formatAttempts < 2 {
		t.Fatalf("expected format_coverage retry, got %d attempt(s)", formatAttempts)
	}
}

func setupDartCoverageCommand(t *testing.T, lcov string) {
	t.Helper()
	setupDartCoverageWorkdir(t, setupCoverageConfig())
	stubDartCoverage(t, lcov)
}

func writeDartCoverageFixture(lcov string) error {
	dir := filepath.Join(".dart_tool", "coverage")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "lcov.info"), []byte(lcov), 0o644)
}

func dartCoverageRecord(source string, found, hit int) string {
	return fmt.Sprintf("SF:%s\nLF:%d\nLH:%d\nend_of_record\n", source, found, hit)
}

func stubDartCoverage(t *testing.T, lcov string) {
	t.Helper()
	old := runCommandCapture
	t.Cleanup(func() { runCommandCapture = old })
	runCommandCapture = func(name string, args []string, env []string) (string, string, error) {
		if name == "dart" && len(args) >= 3 && args[0] == "test" && args[1] == "--coverage" {
			return "", "", writeDartCoverageFixture(lcov)
		}
		return "", "", nil
	}
}

func setupDartCoverageWorkdir(t *testing.T, cfg string) {
	t.Helper()
	cfg = strings.Replace(cfg, `language:     "go"`, `language:     "dart"`, 1)
	setupTempWorkdirWithConfig(t, cfg)
}
