# Shared from Baldrick Reserve (shared/go/gh-extension/e2e/repo_organisation).
# Edit the Reserve copy first, then sync it into consuming repositories.

import re
import unittest

from . import ROOT, extension_name

SEMVER = r"[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?"


class FlarebyteConfigTest(unittest.TestCase):
    def test_config_has_required_go_extension_settings(self):
        path = ROOT / ".gh-flarebyte.cue"
        self.assertTrue(path.is_file(), "Add .gh-flarebyte.cue at the repository root.")
        config = path.read_text(encoding="utf-8")
        repo = extension_name(ROOT)

        self.assertRegex(config, r"(?m)^\s*package[ \t]+ghflarebyte\b",
                         "Declare the ghflarebyte package.")
        self.assertRegex(config, rf'(?m)^\s*project\s*:\s*\{{[^}}]*\brepo\s*:\s*"{re.escape(repo)}"',
                         f"Set project.repo to {repo}.")
        self.assertRegex(config, r'(?m)^\s*build\s*:\s*\{[^}]*\blanguage\s*:\s*"go"',
                         "Set build.language to go.")

        settings = {
            "branchProtection.enabled": r"\bbranchProtection\s*:\s*\{[^}]*\benabled\s*:\s*true\b",
            "features.squashMerge": r"\bfeatures\s*:\s*\{[^}]*\bsquashMerge\s*:\s*true\b",
            "features.deleteBranchOnMerge": r"\bfeatures\s*:\s*\{[^}]*\bdeleteBranchOnMerge\s*:\s*true\b",
            "topics includes flarebyte-tooling": r'\btopics\s*:\s*\[[^\]]*"flarebyte-tooling"',
            "devOutput.style is summary": r'\bdevOutput\s*:\s*\{[^}]*\bstyle\s*:\s*"summary"',
            "devOutput.showPassed": r"\bdevOutput\s*:\s*\{[^}]*\bshowPassed\s*:\s*true\b",
            "coverage": r"(?m)^\s*coverage\s*:\s*\{",
            "e2e.runtime is python3": r'(?m)^\s*e2e\s*:\s*\{[^}]*\bruntime\s*:\s*"python3"',
        }
        for target in ("linux-amd64", "darwin-arm64"):
            settings[f"build.targets includes {target}"] = (
                rf'(?m)^\s*build\s*:\s*\{{[^}}]*\btargets\s*:\s*\[[^\]]*"{target}"'
            )
        for setting, pattern in settings.items():
            with self.subTest(setting=setting):
                self.assertTrue(re.search(pattern, config), f"Configure {setting} in {path.name}.")

    def test_release_version_prefers_flarebyte_config(self):
        path = ROOT / ".gh-flarebyte.cue"
        config = path.read_text(encoding="utf-8")
        # Keep string literals intact when stripping CUE line comments.
        config = re.sub(r'("(?:\\.|[^"\\])*")|//[^\n]*', r"\1", config)
        release = re.search(r"(?m)^[ \t]*release\s*:\s*\{([^}]*)\}", config)
        self.assertIsNotNone(release, "Configure release.version in .gh-flarebyte.cue.")
        fields = re.findall(
            r'(?:^|\n|,)\s*(version|versionSource)\s*:\s*"([^"\n]*)"',
            release[1],
        )
        self.assertEqual(len(fields), 1,
                         "Set exactly one of release.version and release.versionSource.")
        field, value = fields[0]

        project_file = ROOT / "main.project.yaml"
        if project_file.exists():
            project = project_file.read_text(encoding="utf-8")
            # A mapping whose only leaf is version carries no extra metadata.
            keys = re.findall(
                r"""(?m)^[ \t]*(?:-[ \t]+)?([\w.-]+|'[^'\n]+'|"[^"\n]+")[ \t]*:[ \t]*[^ \t\r\n#]""",
                project,
            )
            list_items = re.search(
                r"""(?m)^[ \t]+-[ \t]+(?!["']?version["']?[ \t]*:)[^ \t#\r\n]""",
                project,
            )
            self.assertTrue(
                any(key.strip("\"'") != "version" for key in keys) or list_items,
                "Keep main.project.yaml only when it has metadata beyond version. "
                "Use release.version in .gh-flarebyte.cue for a standalone release version.",
            )

        if field == "version":
            self.assertRegex(value, rf"\A{SEMVER}\Z", "Set release.version to a semantic version.")
        else:
            self.assertIn(value, ("main.project.yaml", "./main.project.yaml"),
                          "Use release.version in .gh-flarebyte.cue for new Go extensions.")
            self.assertTrue(project_file.is_file(),
                            "Use release.version or provide the legacy main.project.yaml source.")
            version = re.search(r"(?m)^[ \t]*version:[ \t]*([^\r\n]+)", project)
            self.assertIsNotNone(version, "Set a version in main.project.yaml.")
            self.assertRegex(version[1].strip().strip("\"'"), rf"\A{SEMVER}\Z",
                             "Set a semantic version in main.project.yaml.")
