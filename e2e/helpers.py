"""Run the built extension against isolated fixtures."""

import os
import platform
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path
from string import Template

ROOT = Path(__file__).resolve().parents[1]
BINARY = ROOT / ".e2e-bin/gh-flarebyte"
BLOCKED_PATTERNS = (
    "repo update",
    "release create",
    "release upload",
    "api --method POST",
    "api --method PATCH",
    "api --method PUT",
    "api --method DELETE",
)
FAKE_RELEASE = {"GH_FLAREBYTE_FAKE_RELEASE": "1"}

CONFIG_TEMPLATE = Template("""package ghflarebyte

project: { org: "flarebyte", repo: "gh-flarebyte" }
sync: { mode: "push" }
repository: {
  description: "CLI for landing your git commands right"
  defaultBranch: "main"
  homepage: "https://github.com/flarebyte/gh-flarebyte"
  visibility: "public"
  template: false
  topics: ["gh-extension", "github-cli", "git", "flarebyte"]
  labels: [
    {
      name: "bug"
      color: "B60205"
      description: "Something is broken"
    },
$extra_label  ]
}
build: {
  language: "$language"
  outputDir: "build"
  checksumFile: "build/checksums.txt"
  targets: ["linux-amd64"]
}
${extra_settings}release: {
  versionSource: "main.project.yaml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  artifactDir: "build"
  includeChecksums: true
}
""")


def fixture_config(language, *, extra_label="", extra_settings=""):
    return CONFIG_TEMPLATE.substitute(
        language=language, extra_label=extra_label, extra_settings=extra_settings
    )


def run_process(args, *, cwd=ROOT, env=None, timeout=120):
    return subprocess.run(
        args,
        check=False,
        cwd=cwd,
        env=env,
        timeout=timeout,
        capture_output=True,
        encoding="utf-8",
        errors="replace",
    )


def run_cli(args, cwd, extra_env=None, *, timeout=120):
    extra_env = extra_env or {}
    command = " ".join(("gh", "flarebyte", *args))
    if any(pattern in command for pattern in BLOCKED_PATTERNS):
        raise ValueError(f"Refusing to run mutating GitHub command in E2E: {command}")
    if args[:1] == ["release"] and extra_env.get("GH_FLAREBYTE_FAKE_RELEASE") != "1":
        raise ValueError("E2E release requires GH_FLAREBYTE_FAKE_RELEASE=1")
    if not BINARY.is_file():
        BINARY.parent.mkdir(exist_ok=True)
        result = run_process(
            ["go", "build", "-o", BINARY, "./cmd/gh-flarebyte"],
            env=os.environ
            | {
                "GOCACHE": str(ROOT / ".gocache"),
                "GOMODCACHE": str(ROOT / ".gomodcache"),
            },
        )
        if result.returncode:
            raise RuntimeError(f"Failed to build E2E binary:\n{result.stderr}")
    env = os.environ | {"GOCACHE": str(cwd / ".gocache")} | extra_env
    env["GH_FLAREBYTE_FAKE_READONLY"] = "1"
    return run_process([BINARY, *args], cwd=cwd, env=env, timeout=timeout)


def real_integration(language):
    flag = f"GH_FLAREBYTE_{language.upper()}_E2E"
    return unittest.skipUnless(os.environ.get(flag) == "1", f"Set {flag}=1 to run")


def host_target():
    system = {"Darwin": "darwin", "Linux": "linux", "Windows": "windows"}
    arch = {"arm64": "arm64", "aarch64": "arm64", "x86_64": "amd64", "AMD64": "amd64"}
    return f"{system[platform.system()]}-{arch[platform.machine()]}"


def read(path):
    return path.read_text(encoding="utf-8")


def write(path, content):
    path.write_text(content, encoding="utf-8")


class CLITestCase(unittest.TestCase):
    def make_temp_dir(self):
        parent = ROOT / "tmp"
        parent.mkdir(exist_ok=True)
        temp = tempfile.TemporaryDirectory(prefix="e2e-", dir=parent)
        self.addCleanup(temp.cleanup)
        return Path(temp.name)

    def fixture(self, name, *, ignore=None):
        directory = self.make_temp_dir()
        shutil.copytree(
            ROOT / "e2e/fixtures" / name, directory, dirs_exist_ok=True, ignore=ignore
        )
        return directory

    def assert_exit(self, result, code=0):
        self.assertEqual(
            result.returncode,
            code,
            f"{result.args}\nstdout:\n{result.stdout}\nstderr:\n{result.stderr}",
        )

    def init_git(self, directory):
        for args in (
            ["init", "--quiet"],
            ["add", "."],
            [
                "-c",
                "user.name=Fixture",
                "-c",
                "user.email=fixture@example.invalid",
                "commit",
                "--quiet",
                "-m",
                "Fixture",
            ],
        ):
            self.assert_exit(run_process(["git", *args], cwd=directory))
