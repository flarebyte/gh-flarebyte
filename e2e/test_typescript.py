import hashlib
import shutil

from helpers import (
    FAKE_RELEASE,
    CLITestCase,
    host_target,
    read,
    real_integration,
    run_cli,
    run_process,
    write,
)


@real_integration("typescript")
class TypeScriptIntegrationTest(CLITestCase):
    def test_library_and_cli_artifacts_reports_and_failures(self):
        directory = self.fixture("typescript")
        test_path = directory / "test/math.test.ts"
        (directory / "test/math.fixture.ts").rename(test_path)

        def run(*args, env=None):
            return run_cli(list(args), directory, env, timeout=180)

        config_path = directory / ".gh-flarebyte.cue"
        config = read(config_path)
        lock_path = directory / "package-lock.json"
        lock = read(lock_path)
        bunfig_path = directory / "bunfig.toml"
        bunfig = read(bunfig_path)

        for command in ("format", "lint", "test", "build"):
            self.assert_exit(run(command))
        self.assertFalse((directory / "build/checksums.txt").exists())
        report = run("test", "--style", "per_test")
        self.assert_exit(report)
        self.assertIn("✓ test/math.test.ts::adds numbers", report.stdout)
        self.assertIn("↷ test/math.test.ts::skipped test", report.stdout)
        self.assertEqual(run("test", "--failed-only").stdout, "")
        self.assert_exit(run("build", "--target", "linux-amd64"), 2)

        low = run("cov", "--min", "100")
        self.assert_exit(low, 1)
        self.assertIn("coverage below minimum", low.stderr)
        write(config_path, config.replace('style: "summary"', 'style: "per_test"', 1))
        coverage = run("cov", "--min", "0")
        self.assert_exit(coverage)
        self.assertIn("src/math.ts", coverage.stdout)
        self.assertNotIn("test/math.test.ts", coverage.stdout)
        write(config_path, config)
        self.assertEqual(read(bunfig_path), bunfig)

        # c8 --all includes unimported production sources.
        unused_path = directory / "src/unused.ts"
        write(unused_path, "export function unused() { return 7; }\n")
        unused_coverage = run("cov", "--min", "100")
        self.assert_exit(unused_coverage, 1)
        self.assertIn("coverage below minimum", unused_coverage.stderr)
        unused_path.unlink()
        write(bunfig_path, bunfig)

        library_release = run("release", "--draft", env=FAKE_RELEASE)
        self.assert_exit(library_release)
        self.assertIn("v1.2.3", library_release.stdout)
        self.assertIn("without artifacts", library_release.stdout)

        host = host_target()
        cli_config = config.replace(
            'mode: "library"',
            f'mode: "binary"\n mainPackage: "src/cli.ts"\n targets: ["{host}"]',
            1,
        ).replace("includeArtifacts: false", "includeArtifacts: true", 1)
        write(config_path, cli_config)
        self.assert_exit(run("build", "--output-dir", "output with spaces"))
        output = directory / "output with spaces"
        binary = output / f"typescript-fixture-{host}"
        self.assertTrue((output / f"typescript-fixture-{host}.tar.gz").is_file())
        self.assertTrue(binary.is_file())
        for line in read(output / "checksums.txt").strip().splitlines():
            checksum, name = line.split("  ")
            self.assertEqual(
                hashlib.sha256((output / name).read_bytes()).hexdigest(), checksum
            )
        self.assertTrue(binary.stat().st_mode & 0o111)
        executable = run_process([binary])
        self.assert_exit(executable)
        self.assertEqual(executable.stdout.strip(), "5")
        shutil.rmtree(output)
        (directory / "build").mkdir(exist_ok=True)
        write(directory / "build/stale.tar.gz", "stale")
        release = run("release", "--draft", env=FAKE_RELEASE)
        self.assert_exit(release)
        self.assertIn("Release v1.2.3", release.stdout)

        write(config_path, cli_config.replace(f'"{host}"', '"windows-amd64"', 1))
        self.assert_exit(run("build"), 2)
        write(
            config_path,
            cli_config.replace(
                'mainPackage: "src/cli.ts"', 'mainPackage: "src/missing.ts"', 1
            ),
        )
        self.assert_exit(run("build"), 6)

        write(config_path, config)
        tests = read(test_path)
        write(
            test_path,
            tests + "\ntest('deliberate failure', () => assert.equal(1, 2));\n",
        )
        failed = run("test", "--style", "per_test", "--failed-only")
        self.assert_exit(failed, 1)
        self.assertIn("✗ test/math.test.ts::deliberate failure", failed.stdout)
        self.assertNotIn("✓", failed.stdout)
        self.assert_exit(run("build"), 6)
        write(test_path, tests)

        source_path = directory / "src/math.ts"
        source = read(source_path)
        write(source_path, source.replace("return a + b;", "return 'type error';", 1))
        lint = run("lint")
        self.assert_exit(lint, 1)
        self.assertIn("not assignable", lint.stderr)
        self.assert_exit(run("build", "--output-dir", "blocked-output"), 6)
        self.assertFalse((directory / "blocked-output/checksums.txt").exists())
        write(source_path, source + "\nexport function badlyFormatted(){return 1}\n")
        self.assert_exit(run("lint"), 1)
        self.assert_exit(run("format"))
        self.assert_exit(run("lint"))
        write(source_path, source)

        manifest_path = directory / "package.json"
        manifest = read(manifest_path)
        write(manifest_path, manifest.replace("5.9.3", "5.8.3", 1))
        self.assert_exit(run("test"), 1)
        self.assertEqual(read(lock_path), lock)
        write(manifest_path, manifest)
        lock_path.unlink()
        missing_lock = run("test")
        self.assert_exit(missing_lock, 1)
        self.assertIn("package-lock.json", missing_lock.stderr)
        self.assertFalse(lock_path.exists())
        write(lock_path, lock)
        empty_bin = directory / "empty-bin"
        empty_bin.mkdir()
        missing_tool = run("test", env={"PATH": str(empty_bin)})
        self.assert_exit(missing_tool, 1)
        self.assertIn("npm", missing_tool.stderr)
