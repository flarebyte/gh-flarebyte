import hashlib
import json
import os
from pathlib import Path

from helpers import (
    FAKE_RELEASE,
    ROOT,
    CLITestCase,
    read,
    real_integration,
    run_cli,
    run_process,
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

        package = directory / "src/flarebyte_python_fixture/__init__.py"
        write(package, read(package) + "\n\ndef untested():\n    return 42\n")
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

    def test_verified_python_build_info(self):
        project = self.fixture("python")
        output = self.make_temp_dir()
        installed = self.make_temp_dir()
        env = os.environ | {
            "UV_CACHE_DIR": str(ROOT / ".cache/uv"),
            "UV_PYTHON_DOWNLOADS": "never",
        }
        self.init_git(project)
        head = run_process(["git", "rev-parse", "HEAD"], cwd=project).stdout.strip()
        provenance = ["--commit", head, "--date", "2027-01-01T10:00:00Z"]
        generate = ["version", "generate", "--artifact", "sdist", *provenance]
        self.assert_exit(run_cli(generate, project, env))
        dormant = (
            project / ".flarebyte/build-info/python/sdist/_build_info_generated.py"
        )
        original = dormant.read_bytes()
        self.assert_exit(run_cli(generate, project, env))
        self.assertEqual(dormant.read_bytes(), original)

        args = ["build", "--generate-version", *provenance, "--output-dir", str(output)]
        self.assert_exit(run_cli(args, project, env, timeout=180))
        self.assert_exit(run_cli([*args, "--target", "linux-amd64"], project, env), 2)
        self.assertEqual(dormant.read_bytes(), original)
        self.assertFalse(
            (project / "src/flarebyte_python_fixture/_build_info_generated.py").exists()
        )
        self.assertEqual(
            run_process(["git", "status", "--porcelain"], cwd=project).stdout, ""
        )

        (wheel,) = output.glob("*.whl")
        (sdist,) = output.glob("*.tar.gz")
        checksums = {}
        for line in (output / "checksums.txt").read_text().splitlines():
            digest, filename = line.split("  ", 1)
            checksums[filename] = digest
        self.assertEqual(set(checksums), {wheel.name, sdist.name})
        for archive in (wheel, sdist):
            self.assertEqual(
                checksums[archive.name],
                hashlib.sha256(archive.read_bytes()).hexdigest(),
            )

        def installed_info(archive: Path, name: str):
            venv = installed / name
            self.assert_exit(run_process(["uv", "venv", venv], cwd=installed, env=env))
            python = venv / ("Scripts/python.exe" if os.name == "nt" else "bin/python")
            self.assert_exit(
                run_process(
                    [
                        "uv",
                        "pip",
                        "install",
                        "--no-deps",
                        "--offline",
                        "--python",
                        python,
                        archive,
                    ],
                    cwd=installed,
                    env=env,
                )
            )
            result = run_process(
                [
                    python,
                    "-c",
                    "import json; from flarebyte_python_fixture import build_info; print(json.dumps(build_info()))",
                ],
                cwd=installed,
                env={"PATH": ""},
            )
            self.assert_exit(result)
            return json.loads(result.stdout)

        expected = {
            "version": "1.2.3",
            "commit": head,
            "date": "2027-01-01T10:00:00Z",
            "target": {
                "model": "runtime",
                "os": None,
                "arch": None,
                "runtime": "python",
            },
        }
        self.assertEqual(installed_info(wheel, "first-party"), expected)
        downstream = installed / "downstream"
        self.assert_exit(
            run_process(
                [
                    "uv",
                    "build",
                    "--offline",
                    "--no-sources",
                    "--wheel",
                    "--out-dir",
                    downstream,
                    sdist,
                ],
                cwd=installed,
                env=env,
                timeout=120,
            )
        )
        (built,) = downstream.glob("*.whl")
        expected["target"]["model"] = "source"
        self.assertEqual(installed_info(built, "downstream-env"), expected)

        ordinary = installed / "ordinary"
        self.assert_exit(
            run_cli(["build", "--output-dir", str(ordinary)], project, env)
        )
        (unchanged,) = ordinary.glob("*.whl")
        self.assertEqual(installed_info(unchanged, "ordinary-env")["version"], "dev")
