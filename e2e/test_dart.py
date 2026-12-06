import os

from helpers import CLITestCase, fixture_config, read, run_cli, write

DART_CONFIG = fixture_config(
    "dart",
    extra_settings="""devOutput: {
  color: "false"
  style: "summary"
  showPassed: true
}
coverage: {
  min: 80
  enforceMin: true
}
""",
)

DART_STUB = r"""#!/bin/sh
set -eu
printf '%s\n' "$*" >> .dart-invocations.log
if [ "$1" = "format" ]; then
  exit 0
fi
if [ "$1" = "analyze" ]; then
  exit 0
fi
if [ "$1" = "test" ]; then
  if [ "${2:-}" = "-r" ] && [ "${3:-}" = "json" ]; then
    printf '%s\n' '{"type":"testStart","test":{"id":1,"name":"adds numbers"}}'
    printf '%s\n' '{"type":"testDone","test":{"id":1,"name":"adds numbers"},"result":"success","hidden":false}'
    exit 0
  fi
  if [ "${2:-}" = "--coverage" ]; then
    mkdir -p .dart_tool/coverage
    cat > .dart_tool/coverage/lcov.info <<'EOF'
SF:lib/a.dart
LF:10
LH:10
end_of_record
EOF
    exit 0
  fi
  exit 7
fi
exit 1
"""


class DartStubTest(CLITestCase):
    def setUp(self):
        self.directory = self.make_temp_dir()
        write(self.directory / ".gh-flarebyte.cue", DART_CONFIG)
        bin_dir = self.directory / "fake-bin"
        bin_dir.mkdir()
        stub = bin_dir / "dart"
        write(stub, DART_STUB)
        stub.chmod(0o755)
        self.env = {"PATH": os.pathsep.join((str(bin_dir), os.environ.get("PATH", "")))}

    def run_dart(self, *args):
        result = run_cli(list(args), self.directory, self.env)
        self.assert_exit(result)
        return result.stdout

    def test_format(self):
        self.assertIn("FORMAT PASS", self.run_dart("format"))

    def test_per_test(self):
        output = self.run_dart("test", "--style", "per_test")
        self.assertIn("test -r json", read(self.directory / ".dart-invocations.log"))
        self.assertIn("✓ adds numbers", output)
        self.assertIn("TEST PASS", output)

    def test_lint(self):
        self.assertIn("LINT PASS", self.run_dart("lint"))

    def test_coverage(self):
        output = self.run_dart("cov")
        self.assertIn("COV PASS", output)
        self.assertIn("total=100.00%", output)
