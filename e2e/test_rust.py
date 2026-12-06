from helpers import (
    CLITestCase,
    FAKE_RELEASE,
    host_target,
    read,
    real_integration,
    run_cli,
    run_process,
    write,
)


@real_integration("rust")
class RustIntegrationTest(CLITestCase):
    def test_workspace_commands_build_modes_and_releases(self):
        directory = self.fixture("rust")
        # Cargo verifies that package sources are committed.
        self.init_git(directory)

        def run(*args, env=None):
            return run_cli(list(args), directory, env, timeout=180)

        config_path = directory / ".gh-flarebyte.cue"
        config = read(config_path)
        lock_path = directory / "Cargo.lock"
        lock = read(lock_path)

        for command in ("format", "lint", "test", "build"):
            self.assert_exit(run(command))
        tests = run("test", "--style", "per_test")
        self.assert_exit(tests)
        for text in (
            "✓ tests::adds_numbers",
            "↷ tests::ignored_test",
            "✓ adds_negative_numbers",
            "math/src/lib.rs",
        ):
            self.assertIn(text, tests.stdout)
        self.assertEqual(run("test", "--failed-only").stdout, "")
        low = run("cov", "--min", "100")
        self.assert_exit(low, 1)
        self.assertIn("coverage below minimum", low.stderr)
        write(config_path, config.replace('style: "summary"', 'style: "per_test"', 1))
        coverage = run("cov", "--min", "0")
        self.assert_exit(coverage)
        self.assertIn("COV PASS", coverage.stdout)
        self.assertIn("math/src/lib.rs", coverage.stdout)
        write(config_path, config)

        library_release = run("release", "--draft", env=FAKE_RELEASE)
        self.assert_exit(library_release)
        self.assertIn("v1.2.3", library_release.stdout)
        self.assertIn("without artifacts", library_release.stdout)

        package_config = config.replace(
            'mode: "library"', 'mode: "package"', 1
        ).replace("includeArtifacts: false", "includeArtifacts: true", 1)
        write(config_path, package_config)
        self.assert_exit(run("build", "--output-dir", "output with spaces"))
        self.assertEqual(
            {path.name for path in (directory / "output with spaces").iterdir()},
            {
                "checksums.txt",
                "flarebyte-rust-app-1.2.3.crate",
                "flarebyte-rust-math-1.2.3.crate",
            },
        )
        self.assert_exit(run("release", "--draft", env=FAKE_RELEASE))
        self.assert_exit(run("build", "--target", "linux-amd64"), 2)

        target = host_target()
        write(
            config_path,
            package_config.replace(
                'mode: "package"', f'mode: "binary"\n  targets: ["{target}"]', 1
            ),
        )
        self.assert_exit(run("build"))
        windows = target.startswith("windows-")
        name = f"rust-fixture-{target}"
        executable = directory / "build" / (name + (".exe" if windows else ""))
        archive = directory / "build" / (name + (".zip" if windows else ".tar.gz"))
        self.assertTrue(executable.is_file())
        self.assertTrue(archive.is_file())
        result = run_process([executable])
        self.assert_exit(result)
        self.assertEqual(result.stdout.strip(), "5")
        self.assert_exit(run("release", "--draft", env=FAKE_RELEASE))

        write(config_path, config)
        source_path = directory / "math/src/lib.rs"
        source = read(source_path)
        write(
            source_path,
            source + "\n#[test]\nfn deliberate_failure() { assert_eq!(1, 2); }\n",
        )
        failure = run("test", "--style", "per_test", "--failed-only")
        self.assert_exit(failure, 1)
        self.assertIn("✗ deliberate_failure", failure.stdout)
        self.assertNotIn("✓", failure.stdout)
        self.assertIn("assertion", failure.stderr)
        self.assert_exit(run("build"), 6)
        write(source_path, source + "\nfn unused_function() {}\n")
        lint = run("lint")
        self.assert_exit(lint, 1)
        self.assertIn("unused_function", lint.stderr)
        write(source_path, "this is not Rust")
        self.assert_exit(run("test"), 1)
        write(source_path, source)

        manifest = directory / "math/Cargo.toml"
        write(
            manifest,
            read(manifest).replace("version.workspace = true", 'version = "1.2.4"', 1),
        )
        stale = run("test")
        self.assert_exit(stale, 1)
        self.assertIn("lock", stale.stderr)
        self.assertEqual(read(lock_path), lock)
        empty_bin = directory / "empty-bin"
        empty_bin.mkdir()
        missing = run("test", env={"PATH": str(empty_bin)})
        self.assert_exit(missing, 1)
        self.assertIn("cargo", missing.stderr)
