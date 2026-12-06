import hashlib
import shutil

from helpers import (
    CLITestCase,
    FAKE_RELEASE,
    read,
    real_integration,
    run_cli,
    run_process,
    write,
)


@real_integration("kotlin")
class KotlinIntegrationTest(CLITestCase):
    def test_shared_commands_distribution_and_release_policy(self):
        directory = self.fixture(
            "kotlin", ignore=shutil.ignore_patterns(".gradle", "build", ".kotlin")
        )

        def run(*args, env=None):
            return run_cli(list(args), directory, env, timeout=1500)

        config_path = directory / ".gh-flarebyte.cue"
        config = read(config_path)
        lock_path = directory / "gradle.lockfile"
        lock = read(lock_path)
        for args in (
            ("config", "validate"),
            ("format",),
            ("lint",),
            ("test",),
            ("build",),
        ):
            self.assert_exit(run(*args))
        self.assertFalse((directory / "dist/checksums.txt").exists())
        per_test = run("test", "--style", "per_test")
        self.assert_exit(per_test)
        self.assertIn("✓ fixture.MathTest::adds()", per_test.stdout)
        self.assertIn("↷ fixture.MathTest::skipped()", per_test.stdout)
        self.assertEqual(run("test", "--failed-only").stdout, "")
        self.assert_exit(run("cov", "--min", "0"))
        low = run("cov", "--min", "100")
        self.assert_exit(low, 1)
        self.assertIn("coverage below minimum", low.stderr)
        self.assert_exit(run("build", "--target", "linux-amd64"), 2)
        library_release = run("release", "--draft", env=FAKE_RELEASE)
        self.assert_exit(library_release)
        self.assertIn("without artifacts", library_release.stdout)

        gradle_path = directory / "build.gradle.kts"
        write(
            gradle_path,
            read(gradle_path).replace("plugins {", "plugins {\n    application", 1)
            + '\napplication { mainClass.set("fixture.MainKt") }\n',
        )
        write(
            config_path,
            config.replace('mode: "library"', 'mode: "binary"', 1).replace(
                "includeArtifacts: false", "includeArtifacts: true", 1
            ),
        )
        self.assert_exit(run("build", "--output-dir", "output with spaces"))
        output = directory / "output with spaces"
        archive = output / "kotlin-fixture-1.2.3.zip"
        self.assertEqual(
            {p.name for p in output.iterdir()}, {"checksums.txt", archive.name}
        )
        checksum = hashlib.sha256(archive.read_bytes()).hexdigest()
        self.assertEqual(
            read(output / "checksums.txt"), f"{checksum}  {archive.name}\n"
        )
        extracted = directory / "unpacked"
        extracted.mkdir()
        self.assert_exit(run_process(["unzip", "-q", archive, "-d", extracted]))
        (root,) = extracted.iterdir()
        cli = run_process([root / "bin/kotlin-fixture"])
        self.assert_exit(cli)
        self.assertEqual(cli.stdout, "sum=5\n")
        (directory / "dist").mkdir(exist_ok=True)
        write(directory / "dist/stale.zip", "stale")
        release = run("release", "--draft", env=FAKE_RELEASE)
        self.assert_exit(release)
        self.assertIn("v1.2.3", release.stdout)
        self.assertEqual(read(lock_path), lock)

        source_path = directory / "src/test/kotlin/fixture/MathTest.kt"
        source = read(source_path)
        write(source_path, source.replace("assertEquals(5,", "assertEquals(99,", 1))
        failed = run("test", "--style", "per_test", "--failed-only")
        self.assert_exit(failed, 1)
        self.assertIn("✗ fixture.MathTest::adds()", failed.stdout)
        write(source_path, source)
        lock_path.unlink()
        missing = run("test")
        self.assert_exit(missing, 1)
        self.assertIn("gradle.lockfile", missing.stderr)
