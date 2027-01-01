import hashlib
import json
import os
import sys
import tempfile
import unittest
from datetime import UTC, datetime
from pathlib import Path

from helpers import (
    ROOT,
    CLITestCase,
    fixture_config,
    host_target,
    run_cli,
    run_process,
    write,
)


@unittest.skipIf(sys.platform == "win32", "Requires atomic file replacement")
class VersionGenerateTest(CLITestCase):
    def write_project(self, root):
        target = host_target()
        config = fixture_config("go").replace(
            'targets: ["linux-amd64"]',
            f'targets: ["{target}"]\n'
            '  versionInfo: { path: "build_info_generated.go" }',
        )
        write(root / ".gh-flarebyte.cue", config)
        write(root / "main.project.yaml", "version: 1.2.3\n")
        write(root / ".gitignore", "/build_info_generated.go\n")
        write(root / "go.mod", "module example.com/buildinfofixture\n\ngo 1.24.1\n")
        write(
            root / "main.go",
            'package main\nimport "fmt"\nfunc main() { fmt.Println(generatedBuildInfoJSON) }\n',
        )
        write(
            root / "build_info_default.go",
            '//go:build !flarebyte_build_info\n\npackage main\nconst generatedBuildInfoJSON = "dev"\n',
        )

    def test_checked_out_commit_generates_stable_go_source(self):
        root = self.make_temp_dir()
        self.write_project(root)
        self.init_git(root)
        head = run_process(["git", "rev-parse", "HEAD"], cwd=root).stdout.strip()
        args = [
            "version",
            "generate",
            "--commit",
            head,
            "--date",
            "2027-01-01T10:00:00Z",
        ]
        generated = root / "build_info_generated.go"
        self.assert_exit(run_cli(args, root))
        first_bytes = generated.read_bytes()
        first_time = generated.stat().st_mtime_ns
        self.assert_exit(run_cli(args, root))
        self.assertEqual(generated.read_bytes(), first_bytes)
        self.assertEqual(generated.stat().st_mtime_ns, first_time)

        os_name, arch = host_target().split("-", 1)
        go_env = os.environ | {"GOCACHE": str(ROOT / ".gocache")}
        normal = run_process(["go", "run", "."], cwd=root, env=go_env)
        self.assert_exit(normal)
        self.assertEqual(normal.stdout.strip(), "dev")
        tagged = run_process(
            ["go", "run", "-tags", "flarebyte_build_info", "."], cwd=root, env=go_env
        )
        self.assert_exit(tagged)
        self.assertEqual(
            json.loads(tagged.stdout),
            {
                "version": "1.2.3",
                "commit": head,
                "date": "2027-01-01T10:00:00Z",
                "target": {
                    "model": "native",
                    "os": os_name,
                    "arch": arch,
                    "runtime": None,
                },
            },
        )
        self.assert_exit(
            run_cli(
                ["version", "generate", "--github-actions"],
                root,
                {"GITHUB_ACTIONS": "true", "GITHUB_SHA": head},
            )
        )
        commit_date = run_process(
            ["git", "show", "-s", "--format=%ct", head], cwd=root
        ).stdout.strip()
        expected_date = datetime.fromtimestamp(int(commit_date), UTC).strftime(
            "%Y-%m-%dT%H:%M:%SZ"
        )
        self.assertIn(expected_date, generated.read_text())
        self.assertEqual(
            run_process(["git", "status", "--porcelain"], cwd=root).stdout, ""
        )
        previous = generated.read_bytes()
        for invalid in (
            ["--commit", "abc123"],
            ["--commit", head, "--date", "2027-02-29T10:00:00Z"],
            ["--commit", head, "--target", "unsupported-target"],
            ["--commit", head, "--github-actions"],
        ):
            with self.subTest(invalid=invalid):
                self.assert_exit(run_cli(["version", "generate", *invalid], root), 2)
        wrong_commit = run_cli(["version", "generate", "--commit", "a" * 40], root)
        self.assert_exit(wrong_commit, 1)
        self.assertIn("does not match checkout HEAD", wrong_commit.stderr)
        self.assertEqual(generated.read_bytes(), previous)
        write(root / "main.go", "package main\n")
        rejected = run_cli(args, root)
        self.assert_exit(rejected, 1)
        self.assertIn("tracked changes", rejected.stderr)
        self.assertEqual(generated.read_bytes(), previous)

    def test_go_build_embeds_native_and_foreign_records(self):
        root = self.make_temp_dir()
        self.write_project(root)
        native = host_target()
        foreign = "darwin-arm64" if native == "linux-amd64" else "linux-amd64"
        config = root / ".gh-flarebyte.cue"
        write(
            config,
            config.read_text().replace(
                f'targets: ["{native}"]',
                f'targets: ["{native}", "{foreign}"]\n'
                '  mainPackage: "."\n  artifactTargetSuffix: false',
            ),
        )
        write(
            root / ".gitignore",
            "/build_info_generated.go\n/release assets/\n",
        )
        write(
            root / "main.go",
            'package main\nimport "fmt"\nfunc main() { fmt.Println(generatedBuildInfo()) }\n',
        )
        write(
            root / "build_info_default.go",
            "//go:build !flarebyte_build_info\n\npackage main\n"
            'func generatedBuildInfo() string { return "dev" }\n',
        )
        self.init_git(root)
        head = run_process(["git", "rev-parse", "HEAD"], cwd=root).stdout.strip()
        args = [
            "build",
            "--generate-version",
            "--commit",
            head,
            "--date",
            "2027-01-01T10:00:00Z",
            "--output-dir",
            "release assets",
        ]
        env = {"GOCACHE": str(ROOT / ".gocache")}
        self.assert_exit(run_cli(args, root, env))
        output = root / "release assets"
        for target in (native, foreign):
            os_name, arch = target.split("-", 1)
            expected = {
                "version": "1.2.3",
                "commit": head,
                "date": "2027-01-01T10:00:00Z",
                "target": {
                    "model": "native",
                    "os": os_name,
                    "arch": arch,
                    "runtime": None,
                },
            }
            artifact = output / target / f"gh-flarebyte-{target}"
            data = artifact.read_bytes()
            marker = b"\x00gh-flarebyte-build-info-v1:"
            self.assertIn(marker, data)
            self.assertEqual(
                json.loads(data.split(marker, 1)[1].split(b"\x00", 1)[0]), expected
            )
            if target == native:
                executed = run_process(
                    [artifact, "--version"], cwd=output, env={"PATH": ""}
                )
                self.assert_exit(executed)
                self.assertEqual(json.loads(executed.stdout), expected)
        checksums = output / "checksums.txt"
        original = checksums.read_text()
        self.assertEqual(len(original.splitlines()), 4)
        for line in original.splitlines():
            digest, artifact = line.split("  ", 1)
            self.assertEqual(
                hashlib.sha256((output / artifact).read_bytes()).hexdigest(), digest
            )
        self.assertFalse((root / "build_info_generated.go").exists())
        self.assertEqual(
            run_process(["git", "status", "--porcelain"], cwd=root).stdout, ""
        )

        rejected = run_cli(args, root, env | {"GOFLAGS": "'-overlay=missing.json'"})
        self.assert_exit(rejected, 6)
        self.assertIn("quoted GOFLAGS", rejected.stderr)
        self.assertEqual(checksums.read_text(), original)
        locked = output / ".flarebyte-build.lock"
        write(locked, "another build")
        rejected = run_cli(args, root, env)
        self.assert_exit(rejected, 6)
        self.assertIn("reserve generated build output", rejected.stderr)
        self.assertEqual(locked.read_text(), "another build")
        self.assertEqual(checksums.read_text(), original)
        self.assert_exit(run_cli(["build", "--commit", head], root, env), 2)

    def test_go_build_rejects_output_aliasing_tracked_source(self):
        root = self.make_temp_dir()
        self.write_project(root)
        (root / "build").mkdir()
        authored = root / "build/readme.txt"
        write(authored, "tracked input")
        self.init_git(root)
        head = run_process(["git", "rev-parse", "HEAD"], cwd=root).stdout.strip()
        result = run_cli(
            ["build", "--generate-version", "--commit", head, "--output-dir", "BUILD"],
            root,
        )
        self.assert_exit(result, 6)
        self.assertIn("overlaps tracked source", result.stderr)
        self.assertEqual(authored.read_text(), "tracked input")

    def test_go_build_rejects_an_unused_generated_record(self):
        root = self.make_temp_dir()
        self.write_project(root)
        cfg = root / ".gh-flarebyte.cue"
        write(
            cfg,
            cfg.read_text().replace(
                'language: "go"', 'language: "go"\n  mainPackage: "."'
            ),
        )
        self.init_git(root)
        head = run_process(["git", "rev-parse", "HEAD"], cwd=root).stdout.strip()
        rejected = run_cli(
            ["build", "--generate-version", "--commit", head],
            root,
            {"GOCACHE": str(ROOT / ".gocache")},
        )
        self.assert_exit(rejected, 6)
        self.assertIn("does not retain generated metadata", rejected.stderr)
        self.assertFalse((root / "build/checksums.txt").exists())

    def test_gitless_export_and_unsafe_destination(self):
        directory = tempfile.TemporaryDirectory(prefix="flarebyte-export-")
        self.addCleanup(directory.cleanup)
        root = Path(directory.name)
        self.write_project(root)
        version_file = root / "main.project.yaml"
        version_file.rename(root / "release.data")
        version_file.symlink_to("release.data")
        args = [
            "version",
            "generate",
            "--commit",
            "a" * 40,
            "--date",
            "2027-01-01T10:00:00Z",
        ]
        generated = root / "build_info_generated.go"
        self.assert_exit(run_cli(args, root, {"PATH": ""}))
        write(generated, "package main\n")
        rejected = run_cli(args, root, {"PATH": ""})
        self.assert_exit(rejected, 1)
        self.assertIn("refusing to overwrite", rejected.stderr)
        self.assertEqual(generated.read_text(), "package main\n")
        generated.unlink()
        authored = root / "authored.go"
        write(authored, "package main\n")
        generated.symlink_to(authored)
        rejected = run_cli(args, root, {"PATH": ""})
        self.assert_exit(rejected, 1)
        self.assertIn("unsafe metadata destination", rejected.stderr)
        self.assertEqual(authored.read_text(), "package main\n")
        generated.unlink()
        write(root / "main.project.yaml", "version: 01.2.3\n")
        rejected = run_cli(args, root, {"PATH": ""})
        self.assert_exit(rejected, 1)
        self.assertIn("semantic release version", rejected.stderr)
        self.assertFalse(generated.exists())
