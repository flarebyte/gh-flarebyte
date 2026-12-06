from helpers import (
    CLITestCase,
    FAKE_RELEASE,
    ROOT,
    read,
    real_integration,
    run_cli,
    write,
)


@real_integration("python")
class PythonIntegrationTest(CLITestCase):
    def test_developer_commands_packaging_and_release(self):
        directory = self.fixture("python")
        env = {"UV_CACHE_DIR": str(ROOT / ".cache/uv"), "UV_PYTHON_DOWNLOADS": "never"}

        def run(*args, extra_env=None):
            return run_cli(list(args), directory, env | (extra_env or {}))

        lock_path = directory / "uv.lock"
        lock = read(lock_path)
        for command in ("format", "lint", "test", "cov"):
            result = run(command)
            self.assert_exit(result)
            self.assertIn(f"{command.upper()} PASS", result.stdout)
        per_test = run("test", "--style", "per_test")
        self.assert_exit(per_test)
        self.assertIn("✓ tests.test_math::test_add", per_test.stdout)
        self.assertIn("↷ tests.test_math::test_skipped", per_test.stdout)
        quiet = run("test", "--failed-only")
        self.assert_exit(quiet)
        self.assertEqual(quiet.stdout, "")

        self.assert_exit(run("build", "--output-dir", "output with spaces"))
        assets = {path.name for path in (directory / "output with spaces").iterdir()}
        self.assertTrue(any(name.endswith(".whl") for name in assets))
        self.assertTrue(any(name.endswith(".tar.gz") for name in assets))
        self.assertIn("checksums.txt", assets)
        release = run("release", "--draft", extra_env=FAKE_RELEASE)
        self.assert_exit(release)
        self.assertIn("Release v1.2.3", release.stdout)

        failure_path = directory / "tests/test_failure.py"
        write(failure_path, "def test_failure():\n    assert False\n")
        failure = run("test", "--style", "per_test", "--failed-only")
        self.assert_exit(failure, 1)
        self.assertIn("✗ tests.test_failure::test_failure", failure.stdout)
        self.assertNotIn("✓", failure.stdout)
        self.assertIn("assert False", failure.stderr)

        write(
            directory / "src/flarebyte_python_fixture/__init__.py",
            "def add(left, right):\n    return left + right\n\ndef untested():\n    return 42\n",
        )
        write(failure_path, "")
        low = run("cov", "--min", "100")
        self.assert_exit(low, 1)
        self.assertIn("coverage below minimum", low.stderr)
        self.assert_exit(run("cov", "--min", "50"))

        write(directory / "src/lint_failure.py", "import os\n")
        lint = run("lint")
        self.assert_exit(lint, 1)
        self.assertIn("F401", lint.stderr)
        target = run("build", "--target", "linux-amd64")
        self.assert_exit(target, 2)
        self.assertIn("--target is not supported", target.stderr)

        project_path = directory / "pyproject.toml"
        write(
            project_path,
            read(project_path).replace('version = "1.2.3"', 'version = "1.2.4"', 1),
        )
        stale = run("test")
        self.assert_exit(stale, 1)
        self.assertIn("lockfile", stale.stderr)
        self.assertEqual(read(lock_path), lock)

        empty_bin = directory / "empty-bin"
        empty_bin.mkdir()
        missing = run("test", extra_env={"PATH": str(empty_bin)})
        self.assert_exit(missing, 1)
        self.assertIn("uv", missing.stderr)
