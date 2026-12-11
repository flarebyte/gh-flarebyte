import time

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


@real_integration("swift")
class SwiftIntegrationTest(CLITestCase):
    def timed_cli(self, scenario, directory, args, *, env=None, timeout=120):
        start = time.monotonic()
        try:
            return run_cli(list(args), directory, env, timeout=timeout)
        finally:
            print(
                f"SwiftPM {scenario}: {' '.join(args)} took {time.monotonic() - start:.2f}s",
                flush=True,
            )

    def test_direct_source_control_dependency(self):
        self.check_source_control_dependency("direct")

    def test_transitive_source_control_dependency(self):
        self.check_source_control_dependency("transitive")

    def check_source_control_dependency(self, kind):
        directory = self.fixture("swift")
        dependency = self.make_temp_dir()

        def run(*args):
            return self.timed_cli(kind, directory, args)

        (dependency / "Sources/Dependency").mkdir(parents=True)
        write(
            dependency / "Package.swift",
            """// swift-tools-version: 6.0
import PackageDescription
let package = Package(name: "Dependency", products: [.library(name: "Dependency", targets: ["Dependency"])], targets: [.target(name: "Dependency")])
""",
        )
        write(
            dependency / "Sources/Dependency/Dependency.swift", "public let value = 1\n"
        )
        self.init_git(dependency)
        for tag in ("1.0.0", "1.1.0"):
            self.assert_exit(run_process(["git", "tag", tag], cwd=dependency))

        manifest_path = directory / "Package.swift"
        dependency_manifest = manifest_path
        package = f'.package(url: "file://{dependency}", exact: "1.0.0")'
        product = f'.product(name: "Dependency", package: "{dependency.name}")'
        if kind == "transitive":
            bridge = self.make_temp_dir()
            (bridge / "Sources/Bridge").mkdir(parents=True)
            dependency_manifest = bridge / "Package.swift"
            write(
                dependency_manifest,
                f"""// swift-tools-version: 6.0
import PackageDescription
let package = Package(name: "Bridge", products: [.library(name: "Bridge", targets: ["Bridge"])], dependencies: [{package}], targets: [.target(name: "Bridge", dependencies: [{product}])])
""",
            )
            write(
                bridge / "Sources/Bridge/Bridge.swift",
                "import Dependency\npublic let bridgeValue = value\n",
            )
            package = f'.package(path: "{bridge}")'
            product = f'.product(name: "Bridge", package: "{bridge.name}")'

        manifest = (
            read(manifest_path)
            .replace(
                "targets: [\n    .target",
                f"dependencies: [{package}],\n  targets: [\n    .target",
                1,
            )
            .replace(
                'dependencies: ["FixtureMath"]',
                f'dependencies: ["FixtureMath", {product}]',
                1,
            )
        )
        write(manifest_path, manifest)
        self.assert_exit(run_process(["swift", "package", "resolve"], cwd=directory))
        lock_path = directory / "Package.resolved"
        lock = read(lock_path)
        self.assert_exit(run("test"))
        self.assertEqual(read(lock_path), lock)
        lock_path.unlink()
        missing = run("test")
        self.assert_exit(missing, 1)
        self.assertIn("resolved", missing.stderr)
        self.assertFalse(lock_path.exists())
        write(lock_path, lock)
        write(
            dependency_manifest,
            read(dependency_manifest).replace('exact: "1.0.0"', 'exact: "1.1.0"', 1),
        )
        stale = run("test")
        self.assert_exit(stale, 1)
        self.assertIn("resolved", stale.stderr)
        self.assertEqual(read(lock_path), lock)

    def test_developer_commands_frameworks_builds_and_releases(self):
        directory = self.fixture("swift")

        def run(*args, env=None):
            return self.timed_cli(
                "developer commands", directory, args, env=env, timeout=600
            )

        config_path = directory / ".gh-flarebyte.cue"
        config = read(config_path)
        for command in ("format", "lint", "test", "build"):
            self.assert_exit(run(command))
        report = run("test", "--style", "per_test")
        self.assert_exit(report)
        for text in (
            "testAddition",
            "modernAddition",
            "↷",
            "modernSkipped",
            "testSkipped",
            "tests=5",
        ):
            self.assertIn(text, report.stdout)
        # Parameterized cases are reported as one aggregate function.
        self.assertEqual(report.stdout.count("parameterizedAddition"), 1)
        self.assertEqual(run("test", "--failed-only").stdout, "")
        coverage = run("cov", "--min", "100")
        self.assert_exit(coverage, 1)
        self.assertIn("coverage below minimum", coverage.stderr)
        write(config_path, config.replace('style: "summary"', 'style: "per_test"', 1))
        passing = run("cov", "--min", "0")
        self.assert_exit(passing)
        self.assertIn("Sources/FixtureMath/Math.swift", passing.stdout)
        self.assertNotIn("Tests/", passing.stdout)
        write(config_path, config)
        library_release = run("release", "--draft", env=FAKE_RELEASE)
        self.assert_exit(library_release)
        self.assertIn("v1.2.3", library_release.stdout)
        self.assertIn("without artifacts", library_release.stdout)

        target = host_target()
        binary_config = config.replace(
            'mode: "library"', f'mode: "binary"\n targets: ["{target}"]', 1
        ).replace("includeArtifacts: false", "includeArtifacts: true", 1)
        write(config_path, binary_config)
        self.assert_exit(run("build", "--output-dir", "output with spaces"))
        output = directory / "output with spaces"
        self.assertTrue((output / "checksums.txt").is_file())
        executable = run_process([output / f"swift-fixture-{target}"])
        self.assert_exit(executable)
        self.assertEqual(executable.stdout.strip(), "5")
        self.assert_exit(run("build", "--target", "windows-amd64"), 2)
        (directory / "build").mkdir(exist_ok=True)
        write(directory / "build/stale.tar.gz", "stale")
        release = run("release", "--draft", env=FAKE_RELEASE)
        self.assert_exit(release)
        self.assertNotIn("stale.tar.gz", release.stdout)

        write(config_path, config)
        tests_path = directory / "Tests/FixtureMathTests/MathTests.swift"
        tests = read(tests_path)
        write(
            tests_path, tests.replace("value + 1)", "(value == 2 ? 99 : value + 1))", 1)
        )
        parameterized = run("test", "--style", "per_test", "--failed-only")
        self.assert_exit(parameterized, 1)
        self.assertEqual(parameterized.stdout.count("parameterizedAddition"), 1)
        self.assertIn("✗", parameterized.stdout)
        self.assertNotIn("✓", parameterized.stdout)

        write(
            tests_path, tests + "\n@Test func deliberateFailure() { #expect(1 == 2) }\n"
        )
        failing = run("test", "--style", "per_test", "--failed-only")
        self.assert_exit(failing, 1)
        self.assertIn("✗", failing.stdout)
        self.assertIn("deliberateFailure", failing.stdout)
        self.assertNotIn("✓", failing.stdout)
        self.assertIn("Expectation failed", failing.stderr)
        self.assert_exit(run("build"), 6)
        write(
            tests_path,
            tests.replace(
                "XCTAssertEqual(FixtureMath.add(2, 3), 5)",
                "XCTAssertEqual(FixtureMath.add(2, 3), 6)",
                1,
            ),
        )
        xc_failure = run("test", "--style", "per_test", "--failed-only")
        self.assert_exit(xc_failure, 1)
        self.assertIn("testAddition", xc_failure.stdout)
        self.assertIn("✗", xc_failure.stdout)
        write(tests_path, tests)

        source_path = directory / "Sources/FixtureMath/Math.swift"
        source = read(source_path)
        write(source_path, source + "\npublic func badlyFormatted()->Int{return 1}\n")
        self.assert_exit(run("lint"), 1)
        self.assert_exit(run("format"))
        self.assert_exit(run("lint"))
        write(source_path, source + '\n#warning("fixture compiler warning")\n')
        self.assert_exit(run("format"))
        warning = run("lint")
        self.assert_exit(warning, 1)
        self.assertIn("fixture compiler warning", warning.stderr)
        write(source_path, "this is not Swift")
        self.assert_exit(run("test"), 1)
        write(source_path, source)

        manifest_path = directory / "Package.swift"
        manifest = read(manifest_path)
        write(
            manifest_path,
            manifest.replace(
                "targets: [\n    .target",
                'dependencies: [.package(url: "https://example.invalid/dependency.git", from: "1.0.0")],\n  targets: [\n    .target',
                1,
            ),
        )
        missing_lock = run("test")
        self.assert_exit(missing_lock, 1)
        self.assertIn("Package.resolved", missing_lock.stderr)
        write(manifest_path, manifest)
        empty_bin = directory / "empty-bin"
        empty_bin.mkdir()
        missing = run("test", env={"PATH": str(empty_bin)})
        self.assert_exit(missing, 1)
        self.assertIn("swift", missing.stderr)
