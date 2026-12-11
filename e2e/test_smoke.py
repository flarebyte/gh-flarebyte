import json

from helpers import ROOT, CLITestCase, fixture_config, read, run_cli, write

AUDIT_CONFIG = fixture_config(
    "go",
    extra_label="""    {
      name: "enhancement"
      color: "0E8A16"
      description: "New feature"
    },
""",
)


class SmokeTest(CLITestCase):
    def test_help_returns_usage(self):
        result = run_cli(["--help"], ROOT)
        self.assert_exit(result)
        self.assertEqual(result.stderr, "")
        self.assertIn("Usage:", result.stdout)
        self.assertIn("gh flarebyte --version [--json]", result.stdout)

    def test_complex_help_without_config(self):
        result = run_cli(["complex", "--help"], self.make_temp_dir())
        self.assert_exit(result)
        self.assertEqual(result.stderr, "")
        self.assertIn("Output format: markdown, json, or yaml", result.stdout)

    def test_version_json_shape(self):
        result = run_cli(["--version", "--json"], ROOT)
        self.assert_exit(result)
        self.assertEqual(result.stderr, "")
        payload = json.loads(result.stdout)
        for key in ("version", "commitId", "date", "os", "arch", "goVersion"):
            self.assertIn(key, payload)

    def test_repo_init_writes_defaults(self):
        directory = self.make_temp_dir()
        result = run_cli(
            ["repo", "init", "--repo", "flarebyte/gh-flarebyte"], directory
        )
        self.assert_exit(result)
        self.assertIn("created ", result.stdout)
        self.assertRegex(result.stdout, "from defaults|from current GitHub state")
        content = read(directory / ".gh-flarebyte.cue")
        self.assertIn('org:  "flarebyte"', content)
        self.assertIn('repo: "gh-flarebyte"', content)

    def test_repo_init_blocks_overwrite(self):
        directory = self.make_temp_dir()
        write(directory / ".gh-flarebyte.cue", "package ghflarebyte\n")
        result = run_cli(
            ["repo", "init", "--repo", "flarebyte/gh-flarebyte"], directory
        )
        self.assert_exit(result, 2)
        self.assertIn("already exists", result.stderr)
        self.assertIn("--overwrite", result.stderr)

    def test_repo_audit_json_shape(self):
        directory = self.make_temp_dir()
        write(directory / ".gh-flarebyte.cue", AUDIT_CONFIG)
        result = run_cli(["repo", "audit", "--json"], directory)
        self.assert_exit(result)
        payload = json.loads(result.stdout)
        self.assertEqual(payload["repo"], "flarebyte/gh-flarebyte")
        self.assertIn("driftCount", payload)
        self.assertIn("hasDrift", payload)
        self.assertIsInstance(payload["diffs"], list)

    def test_repos_mine_json_shape(self):
        result = run_cli(
            ["repos", "mine", "--org", "flarebyte", "--json"], self.make_temp_dir()
        )
        self.assert_exit(result)
        payload = json.loads(result.stdout)
        self.assertEqual(payload["org"], "flarebyte")
        self.assertIn("contributor", payload)
        self.assertIn("count", payload)
        self.assertIsInstance(payload["repos"], list)
