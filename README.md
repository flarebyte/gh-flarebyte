# gh-flarebyte

Use `gh flarebyte` to keep a GitHub repository aligned with the config checked into the repo.

![gh-flarebyte illustration](doc/gh-flarebyte-hero.png)

## What it does

`gh-flarebyte` is a GitHub CLI extension for managing a repository from a local `.gh-flarebyte.cue` file. It helps you:

- bootstrap a repository config
- update repo settings from config
- audit drift between config and GitHub
- sync topics and labels from config
- verify libraries and build CLI artifacts, Python distributions, Rust crate packages, and Kotlin JVM distributions
- publish a GitHub release with or without build artifacts
- discover repositories you contribute to in an organization

## Install and quick start

Install [GitHub CLI](https://cli.github.com/) and authenticate with `gh auth login`
for commands that read or update GitHub. Build and developer commands also need the
toolchain for the configured language; see [Language workflows](#language-workflows).

Install the extension using [GitHub CLI's extension installer](https://cli.github.com/manual/gh_extension_install):

```sh
gh extension install flarebyte/gh-flarebyte
gh flarebyte --version
```

The repository's release configuration builds macOS arm64 and Linux amd64 binaries.
To run from a source checkout, see [local development](CONTRIBUTING.md#local-development).

From the root of a repository you want to manage, replace `OWNER/REPO` with its
GitHub coordinates and initialize the local configuration:

```sh
gh flarebyte repo init --repo OWNER/REPO
```

This writes `.gh-flarebyte.cue` using existing GitHub metadata when available, with
Go binary build defaults and default-branch protection enabled in the config.
Review the file and choose the appropriate language and mode before validating it:

```sh
gh flarebyte config validate
gh flarebyte repo audit
```

Successful validation prints `config is valid:` followed by the absolute config
path. Audit reports differences without updating GitHub and exits with code `3`
when drift exists. If branch protection is enabled, verify the required
[`CI passed` check](#default-branch-protection) on a pull request before applying
the config with `gh flarebyte repo update`.

Run commands from the directory containing `.gh-flarebyte.cue`; the CLI does not
search parent directories. `config validate --config <path>` validates another file
without changing the configuration used by subsequent commands.

Documentation: [language support](#language-support-snapshot),
[contributing](CONTRIBUTING.md), [design notes](doc/design/gh-flarebyte.md),
and [license](LICENSE).

## Commands

### Generate Go build metadata

In a fresh Go binary project checkout, pass the full source commit explicitly.
When several targets are configured, select one with `--target`.

```sh
gh flarebyte version generate --commit "$(git rev-parse HEAD)" --target linux-amd64
```

The command uses `release.version` or `release.versionSource` and defaults the
date to the selected commit's committer time. Use `--date 2027-01-01T10:00:00Z`
to reproduce an exact value, or `--github-actions` in place of `--commit` to
validate the Actions checkout against `GITHUB_SHA`. An exported tree outside
a Git checkout accepts an explicit commit and date without Git installed.

The default output is `internal/buildinfo/build_info_generated.go`. Override
it with a repository-relative `build.versionInfo.path` in an existing Go
package. Ignore the output in Git. Generation rejects dirty checkouts and
other ignored files because they may feed the build, so run it before creating
build outputs or caches. It requires a stable checkout and a host with atomic
file replacement. Use a single writer per destination.

The generated file provides `generatedBuildInfo()` under the
`flarebyte_build_info` Go build tag. Call it from the package's authored version
API and provide a fallback function under the complementary tag. The standalone
file also exposes the tagged `generatedBuildInfoJSON` constant.

To build a participating Go binary, opt in at build time.

```sh
gh flarebyte build --generate-version --commit "$(git rev-parse HEAD)"
```

The build uses an isolated source snapshot per target. In a Git checkout it
copies tracked inputs, so ignored outputs and standalone generated files cannot
feed the build. For a source export, choose an output directory outside the
source tree. The build verifies each compiled record before publishing archives,
executables and checksums. The authored API must consume `generatedBuildInfo()`
so the compiler retains the record. Ordinary builds and the extension's own
version output retain their existing behaviour.

### Generate Python package metadata

For a Hatchling package with a static `MAJOR.MINOR.PATCH` version, opt in to
generate and verify distinct metadata records in a pure `py3-none-any` wheel
and its source distribution.

```sh
gh flarebyte build --generate-version --commit "$(git rev-parse HEAD)"
```

The adapter discovers a package under `src/`. Set `build.versionInfo.path`
to `src/<package>/_build_info_generated.py` when discovery is ambiguous.
Include that exact path in Hatchling's `[tool.hatch.build].artifacts`, and
have the authored package API import `BUILD_INFO` with a development fallback.
The [Python fixture](e2e/fixtures/python) shows the setup.

Use `gh flarebyte version generate --artifact wheel --commit <full-id>` or
select `sdist` to generate a record independently under
`.flarebyte/build-info/python/`. Ignore that directory in Git. The standalone
output stays outside the package. A downstream wheel built from the published
sdist retains the sdist's source identity and can expose it without Git.

### Repo sync

- `gh flarebyte repo init --repo <owner/name> [--overwrite]` creates or seeds `.gh-flarebyte.cue` for a repository.
- `gh flarebyte repo update [--repo <owner/name>] [--confirm-deletions] [--accept-visibility-change-consequences]` applies the repo config to GitHub.
- `gh flarebyte repo audit [--repo <owner/name>] [--json]` compares the local config with the live GitHub repository.
- `gh flarebyte repos mine --org <org> [--json]` lists repositories you contribute to in an organization.

### Build and release

- `gh flarebyte version` shows the checkout version, the committed version on `main`, and the latest GitHub release tag on one line.
- `gh flarebyte build [--target <os-arch>] [--output-dir <path>]` builds the project using the language and mode defined in `.gh-flarebyte.cue`.
- `gh flarebyte release [--draft] [--notes-file <path>]` builds first, then publishes a GitHub release from the configured release policy.
- `build`: Go supports `binary` and `library`; Dart supports `library`; Python 3 with uv supports `package`; Rust supports all three modes; Swift supports `binary` and `library`; TypeScript supports `library` verification and `binary` CLI builds; Kotlin/JVM supports `library` and `binary` CLI distributions.
- `release`: Dart currently supports release with `release.includeArtifacts: false`.

### Dev commands

- `gh flarebyte test [--style summary|per_test] [--color auto|true|false] [--failed-only]` runs tests for the configured build language, with optional per-invocation output overrides.
- `gh flarebyte format` formats the configured build language, optional E2E files, and root-level Markdown.
- `gh flarebyte lint [--color auto|true|false] [--failed-only]` runs static checks for the configured build language and optional E2E files.
- `gh flarebyte cc` finds duplicate source and test code using an installed jscpd, showing at most 10 pairs.
- `gh flarebyte complex [--format markdown|json|yaml]` ranks files by complexity within each language.
- `gh flarebyte doc` validates Seer and Flyb manifests and regenerates documentation.
- `gh flarebyte meta` runs root-level Thoth/Maat pipelines and summarizes metadata changes.
- `gh flarebyte diff [--against main|head] [--format markdown|json|yaml] [--context <lines>]` reports code changes with existing Thoth metadata.
- `gh flarebyte cov [--min <percent>] [--color auto|true|false] [--failed-only]` computes coverage and can fail below a threshold.
- `gh flarebyte e2e` runs an independently configured Bun or Python suite.
- `gh flarebyte script <file> -- [args...]` runs a file from the configured script folder.

See [independent e2e tests and scripts](#independent-e2e-tests-and-scripts) for their configuration.

### Code review reports

```sh
gh flarebyte diff
gh flarebyte diff --against head
gh flarebyte diff --format json --context 20
```

`diff` defaults to the merge base of HEAD and local `main`, including branch commits,
staged and unstaged edits, and nonignored untracked files. Use `--against head` for
uncommitted changes only. Run it from anywhere inside a Git working tree; no project
config, GitHub authentication, or network access is required.

Markdown output lists created, updated, and deleted paths alphabetically, then shows
file history, matching `thoth-meta/**/*.thoth.yaml` documents, and contextual diffs.
New text files are shown in full. File age measures days since the last committed
update; local changes are indicated separately. The command reads metadata without
regenerating it. JSON and YAML provide the same versioned report for automation.
A clean comparison prints `No changes.` in Markdown. Both changed and clean reports
exit successfully; comparison failures exit `1` and invalid flags exit `2`.

### Runtime info

- `gh flarebyte --version` prints the CLI version metadata, including version, commit id, build date, OS/arch, and Go runtime version.
- `gh flarebyte --version --json` prints the same version metadata in a machine-readable JSON shape.

### Configuration checks

- `gh flarebyte config validate [--config <path>]` validates the local configuration without updating GitHub.

Use `gh flarebyte --help` or a command's `--help` for usage. Normal results go to
stdout; diagnostics and developer failure summaries go to stderr. Per-test failure
entries can appear on stdout. `script` forwards child output and exit status.
`e2e` preserves child exit status and shows runner diagnostics when a suite fails.
`test`, `e2e`, `cc`, `meta`, `build`, and text-mode `repo audit` print a timed `PASS` or `FAIL` status.
They use `devOutput.color` for status color and `devOutput.showPassed` to control
the passing status line. Reports such as duplicate locations, metadata counts,
and build artifact paths remain available.

| Exit code | Meaning                                             |
| --------- | --------------------------------------------------- |
| `0`       | Success                                             |
| `1`       | Developer check or command failure                  |
| `2`       | Invalid invocation or configuration                 |
| `3`       | Repository drift found by audit                     |
| `4`       | Update blocked pending deletion confirmation        |
| `5`       | Update blocked pending visibility-change acceptance |
| `6`       | Build failure                                       |
| `7`       | Release failure                                     |

These are the extension's own status codes; scripts and e2e tools can return other
child exit codes. Error details identify the failing configuration field, tool, or target.

## Config

The repo config lives in `.gh-flarebyte.cue`. The CLI reads literal fields in a
constrained CUE-like format; it does not evaluate CUE imports or expressions. The
file is the source of truth for:

- repository metadata such as description, homepage, visibility, and template status
- optional default-branch protection through `repository.branchProtection`
- topics
- labels
- repository feature flags currently enforced by sync/audit: `repository.features.mergeCommit`, `repository.features.rebaseMerge`, `repository.features.squashMerge`, `repository.features.deleteBranchOnMerge`
- build language, mode, and artifact policy
- go command execution env for dev flows (`go.cacheDir`, `go.modCacheDir`, `go.toolchain`)
- go build CGO contract (`go.cgo.enabled`, `go.cgo.cc`, `go.cgo.cxx`)
- dev command output controls (`devOutput.color`, `devOutput.style`, `devOutput.showPassed`)
- coverage threshold policy (`coverage.min`, `coverage.enforceMin`)
- release settings
- additional repository feature fields may exist in config but are not enforced by `repo update` / `repo audit`

Complete configuration example:

```cue
package ghflarebyte

project: {
  org:  "flarebyte"
  repo: "gh-flarebyte"
}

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
  ]
}

build: {
  language: "go"
  mode: "binary"
  outputDir: "build"
  checksumFile: "build/checksums.txt"
  artifactTargetSuffix: true
  targets: ["linux-amd64", "darwin-arm64"]
}

go: {
  cacheDir: "./.gocache"
  modCacheDir: "./.gomodcache"
  toolchain: "local"
  cgo: {
    enabled: false
  }
}

devOutput: {
  color: "auto"
  style: "summary"
  showPassed: true
}

coverage: {
  min: 80
  enforceMin: true
}

release: {
  versionSource: "main.project.yaml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: true
  artifactDir: "build"
  includeChecksums: true
}
```

Set exactly one of `release.version` and `release.versionSource`. Use
`version: "1.2.3"` in the `release` block to set the version directly, or use
`versionSource` to read it from a file. This example reads `version: 1.2.3` from
`main.project.yaml`. Run `gh flarebyte config validate` after editing the configuration.
GitHub release tags combine `release.tagPrefix` with the resolved version. Python
and Rust build tools still take package versions from `pyproject.toml` and
`Cargo.toml`. If you set `release.version` directly, keep it in sync with the
package version so the tag and uploaded packages agree.
Run `gh flarebyte version` before releasing to compare the checkout with local
`main`, or `origin/main` when there is no local `main`. It reads the release
configuration and version source from each side of the comparison. Away from
`main`, equal versions return exit code 1 and identify where to increment the
version. Any different version passes. If main's configured version source file
is missing from the commit, a valid checkout version passes with
`main=unavailable`. The latest GitHub release tag is
informational, and an unsuccessful lookup appears as `latest="unavailable"`.

Configuration validation checks fields and combinations; builds and developer commands
also check the installed toolchain and project files.

### Default-branch protection

`repo init` sets `repository.branchProtection.enabled` to `true` in the generated
config. To enable protection in an existing config, add this inside `repository`:

```cue
branchProtection: {
  enabled: true
  allowAdminCIBypass: true
}
```

This requires PRs with no reviewer approval, blocks force pushes and deletion,
and requires the `CI passed` check from GitHub Actions. Administrators can
explicitly bypass CI when merging a PR; direct pushes remain blocked. Set
`allowAdminCIBypass: false` to require CI for admins too; the default is true.
Bots receive no special bypass. Tools using admin credentials share that admin's
permissions. Feature and patch branches remain unrestricted by this policy.

Before applying protection with `repo update`, commit a PR workflow with a final `CI passed` job that depends
on every CI job, runs even after dependency failures, and succeeds only when all
dependencies succeed. Verify the check appears and behaves correctly on a PR.
This repository's [workflow](.github/workflows/ci.yml) provides an example;
manual releases are separate. Add each new CI job to the aggregate dependencies.
The CLI does not create, inspect, or modify workflows.

Then run from the repository checkout:

```sh
gh flarebyte config validate
gh flarebyte repo update
gh flarebyte repo audit
```

The CLI manages two reserved rulesets, `gh-flarebyte-default-branch-protection`
and `gh-flarebyte-default-branch-ci`, targeting the default branch. Keep those
names reserved for this feature. Updating is repeatable; audit reports drift
without writing. GitHub permissions and repository-plan eligibility must allow
ruleset management; errors identify failed operations. Existing unrelated
policies remain in effect and may still block an admin merge.

Omitting `branchProtection` leaves existing rules unmanaged. To remove only the
managed rulesets, set `enabled: false` and run
`gh flarebyte repo update --confirm-deletions`. Updates stop on error without
rollback. Review reported partial progress
and rerun audit/update after resolving the error.

## Language workflows

The following examples replace the corresponding top-level blocks in the complete
configuration above. Keep the shared `project`, `sync`, and `repository` blocks.
The `go` block configures Go tooling and can be omitted for other languages.

### Go

For a CLI release, use `build.language: "go"` and `build.mode: "binary"`.
Set `build.mainPackage` if the entry point differs from `./cmd/<project.repo>`,
and list the platforms in `build.targets`. Set either `release.version` or
`release.versionSource`, enable `release.includeArtifacts`, and set
`release.artifactDir` to `build.outputDir`. Enable `release.includeChecksums`
to attach the checksum manifest.

From the checkout you intend to ship, run `gh flarebyte config validate`,
`gh flarebyte test`, and `gh flarebyte build`. Inspect the generated
`<project.repo>-<os>-<arch>` binary and check its version output using the
project's version command. With GitHub credentials that can create releases,
run `gh flarebyte release`. It builds again and creates the GitHub release.
Use `--draft` to create a draft on GitHub for review.

The configured release version supplies the GitHub tag. In v0.38.0, the Go
linker flags target Flarebyte's own build-info package. Consumer Go CLIs
must supply their own version output, and there is no configuration field
to inject the release version, commit, or date into a consumer's package.
Use `go version -m <binary>` to inspect Go's embedded build information,
including the VCS revision when Go records it. This is independent of the
GitHub release tag and the application's version output.

Flarebyte currently leaves tag creation to GitHub CLI. If the tag is absent,
GitHub CLI can create it from the current default branch tip. For releases
that must refer to the build commit, verify that the remote tag already
points to the checked-out commit before running `gh flarebyte release`.
The command does not enforce that match. See the
[GitHub CLI release documentation](https://cli.github.com/manual/gh_release_create).

Library verification:

```cue
build: {
  language: "go"
  mode: "library"
  packages: ["./..."]
  runTests: true
}

release: {
  versionSource: "main.project.yaml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: false
}
```

### Dart

Library validation:

```cue
build: {
  language: "dart"
  mode:     "library"
  packages: ["./..."]
  runTests: true
}

coverage: {
  min: 80
  enforceMin: true
}

release: {
  versionSource: "main.project.yaml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: false
}
```

### Python with uv

Package distributions:

```cue
build: {
  language: "python"
  mode: "package"
  runTests: true
  outputDir: "build"
  checksumFile: "build/checksums.txt"
}

devOutput: {
  color: "auto"
  style: "summary"
  showPassed: true
}

coverage: {
  min: 80
  enforceMin: true
}

release: {
  versionSource: "pyproject.toml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  artifactDir: "build"
  includeArtifacts: true
  includeChecksums: true
}
```

Install uv and declare Python support with `[project].requires-python` in `pyproject.toml`.
Use `.python-version` if you want to pin the interpreter. Add the developer tools with
`uv add --dev pytest ruff coverage`, configure their rules in `pyproject.toml`, and commit `uv.lock`.
Commands run through `uv run --locked`: uv may install the locked dependencies into `.venv`,
but a missing or stale lockfile fails rather than being updated. Missing tools are reported as failures.

`test` uses pytest JUnit XML for summaries and per-test output. `format` uses Ruff formatting;
`lint` uses Ruff checks without automatic fixes. `cov` runs pytest under coverage.py and applies
the same `coverage.min`, `coverage.enforceMin`, and `--min` policy as Go and Dart. Configure
`[tool.coverage.run].source` to include your package and measure untested modules.

`build` produces a wheel and source distribution using `uv build --no-sources`, plus SHA-256
checksums. Use an explicit `[build-system]` and pin its build dependencies for repeatable
isolated builds; those dependencies are resolved separately from `uv.lock`.
`--output-dir` relocates both distributions and the checksum manifest.
`release` attaches only files from its fresh build, respecting `release.artifactDir` and
`release.includeChecksums`; `release.includeArtifacts: false` publishes without assets.

Python support covers one package per repository, with no binary mode, target matrix,
or PyPI upload. Keep `build.targets` unset. Package filenames follow Python distribution naming,
so `build.artifactTargetSuffix` does not apply. TOML version sources require a static
`[project].version` following the existing semantic-version rule (for example `1.2.3`).
Dynamic versions and Python-specific versions such as `1.2.3rc1` are unsupported.

### Rust with Cargo

Library verification:

```cue
build: {
  language: "rust"
  mode: "library"
  packages: ["./..."]
  runTests: true
}

coverage: { min: 80, enforceMin: true }
devOutput: { color: "auto", style: "summary", showPassed: true }

release: {
  versionSource: "Cargo.toml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: false
}
```

Rust executable build block:

```cue
build: {
  language: "rust"
  mode: "binary"
  mainPackage: "."
  runTests: true
  outputDir: "build"
  checksumFile: "build/checksums.txt"
  artifactTargetSuffix: true
  targets: ["linux-amd64", "darwin-arm64"]
}
```

For `.crate` distributions, use `mode: "package"`, `packages: ["./..."]`, `outputDir`, and
`checksumFile`, omitting `targets`. For executable or package releases, set
`release.includeArtifacts: true`, `release.artifactDir: "build"`, and optionally
`release.includeChecksums: true`. All artifact-producing Rust builds honor `--output-dir`.

Install a stable Rust toolchain with rustfmt and Clippy. Keep toolchain selection in
`rust-toolchain.toml`, Rust version/edition/lints in `Cargo.toml`, and Cargo configuration in
`.cargo/config.toml`. Commit `Cargo.lock` at the workspace root. Dependency-resolving commands
use `--locked`; a missing or stale lock fails without being rewritten. Formatting also requires
a project manifest and an existing lockfile. Cargo may download locked dependencies and consult the registry during packaging.

`test` runs the whole workspace, including unit, integration, and documentation tests. Standard
harness output supports summaries, `per_test`, ignored tests, and `--failed-only`.
Custom `harness = false` targets support summary style only. `format` uses `cargo fmt --all`;
`lint` uses Clippy across the workspace and all targets, treats warnings as errors, and does not fix code.

`cov` requires `cargo-llvm-cov` (`cargo install cargo-llvm-cov --locked`) and the active toolchain's
`llvm-tools-preview` component (`rustup component add llvm-tools-preview`). It runs workspace
tests and computes total line coverage from LCOV line counts, excluding sources outside the workspace
and generated/dependency directories (`target`, `.cargo`, `.cache`, `vendor`). It uses isolated
temporary coverage artifacts and the shared threshold/output settings. Stable coverage excludes
doctests; ordinary `test` still runs them. Missing coverage components fail with installation guidance.

`build.packages` defaults to `["./..."]`, selecting all workspace members for library/package builds;
explicit values are exact Cargo crate names. Developer commands operate on the whole workspace.
Binary builds use `build.mainPackage`, the directory containing the package's `Cargo.toml`, defaulting
to `"."`. The selected package must have one binary or declare `package.default-run`.
Cargo compiler JSON identifies the executable, avoiding assumptions about Cargo's output filenames.

Library builds compile selected crates without release assets. Binary builds use Cargo's release
profile and the same archive, binary naming, checksums, and target-suffix policy as Go.
Package builds run verified `cargo package --locked` and produce one `.crate` per selected crate;
Cargo's clean-source and registry packaging rules apply. `build.runTests` enables host tests of the
selected crates before any build mode, including cross-compilation.

Rust preserves the shared target names with these mappings:

| Target          | Rust triple                 |
| --------------- | --------------------------- |
| `linux-amd64`   | `x86_64-unknown-linux-gnu`  |
| `linux-arm64`   | `aarch64-unknown-linux-gnu` |
| `darwin-amd64`  | `x86_64-apple-darwin`       |
| `darwin-arm64`  | `aarch64-apple-darwin`      |
| `windows-amd64` | `x86_64-pc-windows-msvc`    |
| `windows-arm64` | `aarch64-pc-windows-msvc`   |

Install the target components and suitable linkers before cross-building. `--target` filters binary
targets or selects a library compile check; package mode rejects it. Custom triples and musl builds
are outside the supported target mapping.

`release.versionSource` can point to a package's `Cargo.toml`, including workspace-inherited
`package.version`. A virtual workspace manifest has no package release version: point to a member
manifest instead. Releases use fresh build assets only, preserve subdirectories when staging into
`release.artifactDir`, and support notes, drafts, and releases without assets. crates.io publishing
is unsupported.

### Swift with Swift Package Manager

Swift support requires a Swift 6+ toolchain and the matching platform SDK. On macOS,
use Xcode or its command-line tools; Linux installations need the Swift toolchain and
its documented system dependencies. Older `swift-tools-version` manifests can still
be used with Swift 6. Keep language versions, compiler settings, dependencies, and
platform requirements in `Package.swift`; keep formatter rules in `.swift-format`.

Reuse the existing repository, output, coverage, and release configuration:

```cue
build: {
  language: "swift"
  mode: "library"
  packages: ["./..."]
  runTests: true
}
devOutput: { color: "auto", style: "summary", showPassed: true }
coverage: { min: 80, enforceMin: true }
release: {
  versionSource: "main.project.yaml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: false
}
```

`build.packages: ["./..."]` verifies all root-package build targets. Exact target names
such as `["MyLibrary"]` select individual build targets; test and plugin targets are
not valid explicit build selections. Developer commands operate on the whole root
package, independently of build selection. `build.runTests` runs the complete package
test suite before library or binary builds.

Executable projects use the same artifact fields as Go and Rust:

```cue
build: {
  language: "swift"
  mode: "binary"
  mainPackage: "my-cli"
  targets: ["darwin-arm64"]
  runTests: true
  outputDir: "build"
  checksumFile: "build/checksums.txt"
  artifactTargetSuffix: true
}
release: {
  versionSource: "main.project.yaml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: true
  artifactDir: "build"
  includeChecksums: true
}
```

`build.mainPackage` identifies a SwiftPM executable **product**, rather than a source
folder. Omit it when the package has exactly one executable product. Builds
support the active compiler's native host on macOS or GNU/Linux with amd64 or arm64:
`darwin-amd64`, `darwin-arm64`, `linux-amd64`, or `linux-arm64`. `build.targets` and
`--target` must match that host. Cross-compilation and Windows builds are not included.
Binary builds use release configuration, discover the output path through SwiftPM,
and produce the existing executable/archive/checksum layout. `--output-dir` relocates
artifacts and checksums. Packaging resource bundles or package-built shared libraries is not supported and fails explicitly.
Executables depend on compatible Swift runtime libraries on their destination systems;
archives do not bundle the Swift runtime or external system libraries.

Swift requires a root `Package.swift`. Packages with remote dependencies also require
`Package.resolved`; generate it with `swift package resolve` and commit it. Dependency-free
and local-only packages do not need an empty lockfile. Resolving commands use
`--force-resolved-versions` so missing or stale resolution fails instead of updating
versions. A preflight check also inspects local dependency manifests so transitive
remote dependencies require the root lockfile before SwiftPM runs resolution.

Developer commands:

- `test` runs XCTest and Swift Testing. XCTest uses serial results checked against its
  summary; Swift Testing uses JSON event schema version 0. Missing or incomplete reports
  fail explicitly. Parameterized Swift Testing functions appear as one aggregated test.
- `format` runs `swift format` on manifest and target-owned Swift files, excluding
  dependencies and generated build files.
- `lint` runs strict formatter lint, then compiles sources and test targets with Swift
  compiler warnings treated as errors. It does not run tests or require SwiftLint.
- `cov` runs instrumented tests in a fresh build directory and reads SwiftPM's LLVM JSON
  export. Coverage counts production-source lines only, excluding tests, dependencies,
  and generated sources. Totals are weighted by line counts and honor `coverage.min`,
  `coverage.enforceMin`, `devOutput.style`, `--min`, and `--failed-only`.

Set `release.version` directly or point `release.versionSource` to a YAML or JSON
file with a `version` field, such as `main.project.yaml`. Swift releases stage only
fresh executable assets and optional checksums, or publish library tags and notes without
assets. Package archives, registry publication, XCFrameworks, Xcode app projects,
signing, and notarization are unsupported.

Swift compatibility checks in `.github/workflows/ci.yml` run on the
`ubuntu-24.04` amd64 image with its preinstalled Swift toolchain. The job reports
the active toolchain and runs the Swift E2E fixture. Hosted results are
available after the workflow is pushed and run; a local pass validates only the local host.
The fixture checks both test frameworks, aggregated parameterized test successes and
failures, coverage thresholds, direct and transitive dependency lock enforcement,
executable packaging, and simulated releases. Releases in this suite never publish
to GitHub. Real Swift integration remains opt-in for local `gh flarebyte e2e` runs.

### Kotlin/JVM with Gradle

Kotlin support uses a committed, executable `gradlew`, its wrapper JAR and properties,
a root `build.gradle.kts` or `build.gradle`, and a root `gradle.lockfile`. Install the
JDK selected by the project's Gradle toolchain. The integration fixture pins Gradle
8.14.6, Kotlin 2.2.21, and JDK 21. Command execution supports macOS and Linux.

Apply `org.jetbrains.kotlin.jvm`, `org.jlleitschuh.gradle.ktlint`, and `jacoco` for
all developer commands. CLI projects also apply `application` and set
`application.mainClass`. Keep plugin versions, dependencies, compiler options, and
JVM toolchain selection in Gradle. Generate the wrapper and resolve dependency
locks before using these commands; the [fixture](e2e/fixtures/kotlin/build.gradle.kts)
includes a `resolveLocks` task. Commit locks for quality-tool configurations too.
Commands enforce strict dependency locking without updating locks.

Library configuration:

```cue
build: {
  language: "kotlin"
  mode: "library"
  packages: ["./..."]
  runTests: true
}
release: {
  versionSource: "main.project.yaml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: false
}
```

For a CLI, replace the build block with:

```cue
build: {
  language: "kotlin"
  mode: "binary"
  runTests: true
  outputDir: "dist"
  checksumFile: "dist/checksums.txt"
}
```

Set `release.includeArtifacts: true`, `release.artifactDir: "dist"`, and
`release.includeChecksums: true` to attach the CLI distribution to GitHub releases.
Keep the library example's version setting, `tagPrefix`, and `notesMode` when
changing its release block for a CLI. Set `release.version` directly or point
`release.versionSource` to a YAML or JSON file with a `version` field, such as
`main.project.yaml`. Both examples use the shared project and repository
configuration above.

- `test` runs the root Gradle `test` task and validates fresh JUnit XML totals.
  It supports the same summary, per-test, color, skipped-test, and failure-only policies.
  Missing reports and empty test suites fail explicitly.
- `format` runs `ktlintFormat`; `lint` runs `ktlintCheck`, `classes`, and
  `testClasses`, with Kotlin and Java compiler warnings treated as errors.
- `cov` runs `test` and `jacocoTestReport`. Production line coverage comes from
  JaCoCo XML, weighted by line counts, with the shared `--min` and enforcement policy.
  Coverage scope follows Gradle's JaCoCo source/class configuration; this is JVM
  bytecode line coverage and may differ from source-level Kotlin tools.
- `build` assembles libraries without release assets, or uses `distZip` for CLIs.
  Both modes honor `runTests`. Builds and reports use an isolated temporary directory.
- CLI archives contain launch scripts and runtime dependency JARs and require a
  compatible Java runtime. Their name is `<repo>-<version>.zip`, with SHA-256 checksums.
  `--output-dir` relocates archives and checksums. Releases attach only fresh assets.

Support covers one root Gradle JVM project, with `packages: ["./..."]`.
`mainPackage`, `targets`, `--target`, and `artifactTargetSuffix` are rejected:
JVM distributions are platform-independent. Multi-project/composite builds, Android,
Multiplatform, native executables, bundled JVMs, and Maven Central publishing are
outside this scope. `e2e` and `script` remain independent of the build language.

### TypeScript with npm and Node

TypeScript unit tests use npm and Node 24+ with `tsx`. Keep a committed
`package-lock.json`, root `package.json`, and `tsconfig.json`. Commands prepare
locked dependencies with `npm ci --ignore-scripts --no-audit --no-fund` and run
project-local tools through Node. Missing or stale lockfiles fail without being
rewritten. Lifecycle scripts are disabled.

Add `typescript` and `tsx` to dev dependencies. Add `c8` for coverage, and
`@biomejs/biome` with `biome.json` or `biome.jsonc` for formatting/linting.
Runtime type definitions belong to the project. For example:

```json
{
  "scripts": {
    "test": "node --import tsx --test test/**/*.test.ts"
  }
}
```

`test` must invoke Node's built-in test runner and inherit `NODE_OPTIONS`:
gh-flarebyte selects a fresh JUnit report through that environment variable.
`tsx` handles execution; `tsc --noEmit` handles type checking. Bun is required
for standalone CLI compilation and Bun-based scripts/e2e suites.
The CUE snippets below replace the build and release sections in a complete config.

**Libraries** use verification mode. This checks types without emitting JavaScript,
declarations, binaries, or release assets. `build.runTests` optionally runs the test suite.

```cue
build: {
  language: "typescript"
  mode: "library"
  packages: ["./..."]
  runTests: true
}
release: {
  versionSource: "package.json"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: false
}
```

**CLIs** use binary mode with an explicit source entry point included in `tsconfig.json`.
The build first checks types, optionally runs tests, then uses `bun build --compile` to
produce a standalone executable with Bun's runtime embedded. It reuses the existing
archive, executable naming, checksum, `--output-dir`, and fresh release asset policies.

```cue
build: {
  language: "typescript"
  mode: "binary"
  mainPackage: "src/cli.ts"
  targets: ["darwin-arm64"]
  runTests: true
  outputDir: "build"
  checksumFile: "build/checksums.txt"
}
release: {
  versionSource: "package.json"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: true
  artifactDir: "build"
  includeChecksums: true
}
```

CLI targets must match the active Bun host: native macOS or GNU/Linux on amd64/arm64.
Library builds reject `mainPackage`, target matrices, and `--target`; they do not silently
become CLI builds. Support covers one root package with `packages: ["./..."]`.
Workspaces, TypeScript project references, Windows, cross-compilation, npm package
archives/publication, and automatic copying of external runtime resources are unsupported. Compiled CLIs disable automatic runtime loading of `.env` and Bun config.

Developer commands operate on the root project:

| Command  | Behavior                                                                          |
| -------- | --------------------------------------------------------------------------------- |
| `format` | Project-local Biome `format --write .`                                            |
| `lint`   | Biome `check .` without fixes, followed by `tsc --project tsconfig.json --noEmit` |
| `test`   | `npm test` with Node JUnit XML and shared summary/per-test output                 |
| `cov`    | Project-local c8 wrapping `npm test`, with source-mapped LCOV line coverage       |

Keep compiler settings in `tsconfig.json`, lint/format rules in Biome, and test
discovery/preloads in the npm test script. Reports use fresh temporary directories.
`coverage.min`, `coverage.enforceMin`, and `--min` control the shared threshold policy.
`--color`, `--failed-only`, `showPassed`, and `devOutput.style` follow the same policies
as the other languages. Existing `bunfig.toml` files do not configure Node unit tests.

Coverage selects production files from `tsconfig.json`, excluding test files/directories,
script/e2e folders, declaration files, dependencies, generated sources, and build outputs.
c8's `--all` includes unimported production sources at zero coverage. Totals are weighted
by executable line counts. Coverage fails if selected sources are absent from its report.

Both library and CLI releases accept a literal `release.version` or a
`release.versionSource` file. The examples use `package.json`'s top-level
`version`. YAML version sources also work.
Library releases contain tags and notes without assets; CLI releases stage only fresh
executables, archives, and optional checksums. No npm publishing occurs.

Run `gh flarebyte format`, `gh flarebyte lint`, `gh flarebyte test`, and
`gh flarebyte cov --min 80` from the project root, then `gh flarebyte build`.
For this repository's real npm/tsx and Bun CLI integration checks, run
`GH_FLAREBYTE_TYPESCRIPT_E2E=1 gh flarebyte e2e`.
That fixture exercises library verification and native CLI execution, coverage policies,
failure handling, checksums, and simulated releases. It runs on macOS in CI; local passes
validate the local host, while hosted results are available after the workflow runs.

## Independent e2e tests and scripts

Optional `e2e` and `script` sections select Bun TypeScript or Python 3 independently
of `build.language`. A Go or Rust project can use either runtime. Unit tests, build,
and release do not automatically run e2e suites.

```cue
e2e: {
  runtime: "bun"
  root: "e2e"
  dependencies: {
    manager: "npm"
    root: "."
  }
}
script: {
  runtime: "python3"
  root: "script"
}
```

Run `gh flarebyte e2e` or `gh flarebyte script release_preflight.py -- --help`.
`script` takes a file relative to its configured folder and forwards arguments after
`--`. Bun accepts `.ts`, `.tsx`, `.mts`, and `.cts`; Python accepts `.py`.
Both commands execute with the repository root as their working directory. Files and
configured folders must remain inside the repository, including after resolving symlinks.
Scripts must remain inside their script folder.

`gh flarebyte lint` and `gh flarebyte format` also process the configured
E2E folder. Bun suites use Biome, and Python suites use Ruff. The commands
look for `node_modules/.bin/biome` or a Ruff executable in `.venv` in the
suite folder first, then in the repository root, then on `PATH`. They execute
installed tools directly and use each tool's config discovery and defaults.

`gh flarebyte format` also formats root-level Markdown with Biome even when
E2E is unconfigured. It looks for Biome in the repository root's
`node_modules/.bin`, then on `PATH`. Run these checks from a trusted checkout
because they can execute project-local tools. On macOS, install a missing
tool with `brew install biome` or `brew install ruff`.

Like `gh flarebyte test`, `gh flarebyte e2e` uses `devOutput.color`, `style`,
and `showPassed`. Summary mode prints a line such as
`TEST PASS duration=715ms tests=10 failed=0 skipped=1`. The `per_test` style adds
individual results. Successful runs show formatted results in place of raw
runner output. Failed runs include captured runner output and diagnostics on stderr.

All config paths are relative to the repository root containing `.gh-flarebyte.cue`;
run commands from that root. Default source folders are `e2e` and `script`.
`dependencies.root: "."` uses shared root dependency files. Set it to the configured
source folder to isolate dependencies there. Omit `dependencies` when no installation
is required; Bun automatic dependency installation is disabled.

Within `dependencies`, `root` defaults to `"."`; `manager` defaults to `"bun"` for
Bun. Select `"npm"` explicitly to share a TypeScript project's npm dependencies.
Python dependencies require an explicit `manager: "uv"`. Supported preparations are:

| Manager | Required files in dependency root   | Preparation                                                     |
| ------- | ----------------------------------- | --------------------------------------------------------------- |
| Bun     | `package.json`, `bun.lock`          | `bun install --frozen-lockfile --ignore-scripts`                |
| npm     | `package.json`, `package-lock.json` | `npm ci --ignore-scripts --no-audit --no-fund`                  |
| uv      | `pyproject.toml`, `uv.lock`         | `uv sync --locked`, then `uv run --project … --no-sync python3` |

Use one JavaScript dependency manager for a shared folder. Separate folders may use
different managers. Bun e2e uses `bun test` with a fresh validated JUnit report;
Python e2e uses standard-library `unittest` discovery of `test_*.py`, with the usual
package discovery rules for subdirectories. Empty suites fail. No additional test
framework is required. Building the application under test belongs in the suite or
an explicitly invoked preparation script.

## Generate decision and design documentation

Run `gh flarebyte doc` from the repository root. It searches `doc` recursively
for `*.seer.cue` decision manifests and `*.flyb.cue` design manifests. It validates
and generates Seer reports first, then validates and generates Flyb reports.
Plain `.cue` files can serve as supporting inputs. The command fails if it
finds zero matching manifests.

The optional `doc` section in `.gh-flarebyte.cue` sets one search root for both
tools. Relative paths are resolved from the config directory.

```cue
doc: {
	inputDir: "doc"
}
```

Run `doc` with trusted manifests. The generators read inputs and write reports
to paths declared by each manifest, which can include paths outside the
checkout. Review input and report paths before running it in a new checkout.
The command uses the shared `devOutput.color` and `devOutput.showPassed` settings.

Install the tools you use on macOS with Homebrew.

- Seer uses `brew install flarebyte/tap/baldrick-seer`. [Seer documentation](https://github.com/flarebyte/baldrick-seer#readme)
- Flyb uses `brew install flarebyte/tap/baldrick-flying-buttress`. [Flyb documentation](https://github.com/flarebyte/baldrick-flying-buttress#readme)

## Metadata pipelines

Run `gh flarebyte meta` from the repository root to execute
`pipeline-*-maat.thoth.cue` files in filename order. Install both tools first:

```sh
brew install flarebyte/tap/thoth-ostraca
npm install --global maat-ostraca
gh flarebyte meta
```

See [Thoth](https://github.com/flarebyte/thoth-ostraca) and
[Maat](https://github.com/flarebyte/maat-ostraca) for installation alternatives
and Node.js requirements. Missing tools produce installation guidance; the
command does not install them.

Each pipeline gets an `OK` or `ERROR` result. Successful tool output is suppressed;
failures include bounded diagnostics. The final summary counts content changes
under `thoth-meta/`, including created and deleted files and partial changes from
failed pipelines. Timestamp-only rewrites do not count as updates. Any failed
pipeline or metadata inspection returns exit code 1; other pipelines continue
after an individual failure. Interrupting the command stops further launches.

Discovery is limited to the current directory and is independent of the build
language. `.gh-flarebyte.cue` is optional and only informs a filename suggestion
when no pipelines exist. That case exits successfully as an explicit no-op and
creates no files. Symlink pipelines and symlinks within the metadata tree are
rejected.

Run only trusted pipelines: Thoth configurations can execute code. Existing
pipelines may invoke `npx maat-ostraca`, whose package resolution and possible
downloads remain controlled by those pipelines, even when `maat` is installed.

## Carbon-copy checks

Run `gh flarebyte cc` from the repository root.
Install [jscpd](https://github.com/kucherenko/jscpd) v4 or v5 on your PATH first:
`brew install jscpd` on macOS or Linux with Homebrew. See the
[official installation guide](https://jscpd.dev/start/installation) for other Linux options.
The command never installs tools or invokes npx.

The only optional setting is:

```cue
cc: { minLines: 10 }
```

`minLines` defaults to 10 and must be a positive integer. The scan covers common
source formats across the repository, including root files, production folders,
and tests; it compares files across folders in the same run. Git ignores and
built-in exclusions remove dependencies, caches, build outputs, documentation,
and common generated filenames. Unrecognized generated filenames may still be scanned.
Repository `.jscpd.json` settings are replaced by the command's fixed policy.
Detection uses jscpd's mild mode and a minimum of 50 tokens as well as `minLines`.

Output lists relative paths and line ranges for the largest 10 duplicate pairs,
with stable ordering and a total/remaining count. Fix those pairs and rerun to
see the rest. Source snippets and raw tool output are omitted. Temporary JSON
reports are cleaned up after each run. A clean scan exits 0; duplicates, missing
tooling, unsupported versions, or scan/report failures exit 1 with diagnostics.

## File complexity report

Run `gh flarebyte complex` from the repository root with `scc` on PATH.
On macOS, run `brew install scc`. See the [scc documentation](https://github.com/boyter/scc).

The report covers the configured build language across the repository and
Python and TypeScript under the configured script and E2E roots. When a tooling
block is absent, the command checks the corresponding `script/` or `e2e/`
directory. Ignore files follow the installed `scc` version. For example, local
`scc` 3.1.0 honors `.gitignore`, while newer versions also support `.sccignore`.

Set optional per-language caps and a shared minimum in `.gh-flarebyte.cue`:

```cue
complex: {
    maxFiles: { go: 15, python: 5 }
    minCodeLines: 100
}
```

Omitted caps default to 10 files per language. The minimum defaults to 100
code lines, excluding blanks and comments. Use 0 to disable the filter.
Markdown is the default. Use `--format json` or `--format yaml` for structured
output. An empty report succeeds.

## CI coverage budget

The [contributor guide](CONTRIBUTING.md#ci-coverage-budget) describes the five macOS test jobs.

## Manual GitHub releases

Maintainers can follow the [manual release workflow](CONTRIBUTING.md#manual-github-releases). It publishes immediately after verification; library and CLI release behavior for managed projects is described in the language guides above.

## Typical workflow

1. Run `gh flarebyte repo init --repo <owner/name>` in a repo that should be managed.
2. Edit `.gh-flarebyte.cue` to match the desired repository state.
3. Run `gh flarebyte config validate` to check the configuration.
4. If branch protection is enabled, verify the [`CI passed` check](#default-branch-protection) on a pull request. Run `gh flarebyte repo update` to sync the repo, then `gh flarebyte repo audit` to check for drift.
5. Run `gh flarebyte test`, `gh flarebyte format`, `gh flarebyte lint`, and `gh flarebyte cov` for local quality checks.
6. Run `gh flarebyte build` and `gh flarebyte release` when you are ready to ship.

## Makefile shortcuts

See [local development and checks](CONTRIBUTING.md#local-development) and the [Makefile shortcuts](CONTRIBUTING.md#makefile-shortcuts). Run `make help` to list available targets.

## Language support snapshot

| Language                 | Build modes                          | Release artifacts                                                                        | Developer commands              |
| ------------------------ | ------------------------------------ | ---------------------------------------------------------------------------------------- | ------------------------------- |
| Go                       | `binary`, `library`                  | Executables, archives, checksums; library releases have no assets                        | `test`, `format`, `lint`, `cov` |
| Dart                     | `library`                            | No assets; requires `release.includeArtifacts: false`                                    | `test`, `format`, `lint`, `cov` |
| Python 3 with uv         | `package`                            | Wheels, source distributions, checksums                                                  | `test`, `format`, `lint`, `cov` |
| Rust with Cargo          | `binary`, `library`, `package`       | Executables, archives, `.crate` packages, checksums; library releases have no assets     | `test`, `format`, `lint`, `cov` |
| Swift with SwiftPM       | `binary`, `library`                  | Native macOS/Linux executables, archives, checksums; library releases have no assets     | `test`, `format`, `lint`, `cov` |
| Kotlin/JVM with Gradle   | `binary` CLI, `library` verification | JVM distribution ZIP and checksums; library releases have no assets                      | `test`, `format`, `lint`, `cov` |
| TypeScript with npm/Node | `binary` CLI, `library` verification | Native macOS/Linux standalone CLIs, archives, checksums; library releases have no assets | `test`, `format`, `lint`, `cov` |

All languages support per-test output and coverage thresholds. Artifact-producing builds
can release without assets by setting `release.includeArtifacts: false`. Language-specific
toolchains, target restrictions, and test-report limitations are described above.

## Notes

- Topics are managed as a flat list of strings.
- Labels are managed as structured objects with `name`, `color`, and `description`.
- Build: Go supports `binary` and `library`; Dart supports `library`; Python supports `package`; Rust supports all three; Swift supports `binary` and `library`; TypeScript supports `library` verification and `binary` CLI builds; Kotlin/JVM supports `library` and `binary` CLI distributions.
- Release: Dart currently supports `release.includeArtifacts: false`.
- `build.mode` defaults to `binary`. Use `library` for Go/Dart/Rust/Swift/TypeScript/Kotlin verification or `package` for Python/Rust distributions. `build.runTests` applies to Go/Dart library builds, Python package builds, and every Rust/Swift/TypeScript/Kotlin build mode.
- `build.mainPackage` controls the Go main package (default `./cmd/<project.repo>`) or Rust manifest directory (default `.`) used for binary builds. Swift uses an executable product name, inferred when unique. TypeScript CLI builds require an explicit source entry point; library builds reject it.
- For Go/Rust/Swift/TypeScript binary builds with one target, `build.artifactTargetSuffix: false` removes the target suffix from the archive name. Multiple-target archive names always include the target; setting this field to `false` also places each target's assets in its own subdirectory. Standalone executable asset names always include `-os-arch`.
- In `library` mode, `--target` selects Go cross-compile checks through `GOOS/GOARCH`, a Rust target triple, or the native Swift host. Dart, TypeScript, and Kotlin reject it. Library checks do not produce release artifacts.
- `go.cgo` uses camelCase keys only: `enabled`, `cc`, `cxx`.
- `go.cacheDir` and `go.modCacheDir` should be project-relative (for example `./.gocache`); `gh flarebyte` resolves them to absolute paths at runtime before invoking Go.
- Absolute `go.cacheDir` and `go.modCacheDir` values still work, but emit portability warnings.
- When `go.cgo.enabled: true`, `gh flarebyte build` sets `CGO_ENABLED=1` (and applies `CC`/`CXX` when configured).
- When `go.cgo.enabled: false`, the build keeps `CGO_ENABLED=0` and fails with a policy error if CGO-backed dependencies are detected.
- `release.includeArtifacts` defaults to `true`. Set it to `false` to publish tag and notes without uploading release assets.
- `gh flarebyte cov --min 90` overrides config coverage threshold for that invocation.
- For Dart projects, `cov` computes total line coverage from `.dart_tool/coverage/lcov.info` and enforces `coverage.min` / `--min` when `coverage.enforceMin` is enabled.
- If `.dart_tool/coverage/lcov.info` is missing after `dart test --coverage`, `cov` attempts to generate it via `coverage:format_coverage`.
- `devOutput.style` supports `summary` and `per_test`.
- `--color` overrides `devOutput.color` for `test`, `lint`, and `cov`.
- `--failed-only` suppresses PASS summary output for `test`, `lint`, and `cov`.
- In `per_test` style, `test` prints `✓/↷/✗` per test for all seven languages and `cov` prints `✓/✗` per coverage entry; with `--failed-only`, only failing entries are shown.
