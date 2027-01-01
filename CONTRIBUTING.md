# Contributing

This repository builds the Go `gh-flarebyte` executable. Its language adapters run
external toolchains; they are not separately published libraries. Usage and managed
project configuration are documented in the [README](README.md).

See [Technical Design](TECHNICAL_DESIGN.md) for the CLI architecture and test layout.

## Local development

Use Go 1.24.1 or newer (see [go.mod](go.mod)), GNU Make or compatible `make`, and Bun
1.3.6, the version pinned in CI. The repository organisation and release-preflight tests use Python
3.11+; CI uses Python 3.12. The core Go CLI can be built without the optional language
SDKs or GitHub credentials.

Install Ruff with `brew install ruff` for the Python E2E lint and format checks.
Install Biome with `make biome-deps` for the locked local version. Its
launcher requires Node.js on `PATH`. The standalone `brew install biome`
version can also run the root Markdown formatter without Node.js when
there is no local launcher. The `make lint-json` and `make format-json`
targets use the locked Biome for the two root JSON files. Ruff's suite
configuration excludes fixture inputs and preserves formatting in files
synced from Baldrick Reserve.

Run the installed GitHub CLI extension from the repository root.

```sh
gh flarebyte config validate
gh flarebyte format
gh flarebyte lint
gh flarebyte test
gh flarebyte e2e
gh flarebyte cov
```

The Go commands inherit the caller's environment. To keep their caches in the
checkout, set `GOCACHE="$PWD/.gocache"` and `GOMODCACHE="$PWD/.gomodcache"` in
your shell environment. The E2E suite covers the Python repository, smoke, and
stub tests. Real language integrations are opt-in.

Run `make build-go` and use `.e2e-bin/gh-flarebyte` when testing CLI changes in
the current checkout or when the installed version lacks a command. CI uses
this binary to exercise the code under review.
The release-preflight tests run with
`python3 -m unittest discover -s script -p 'test_*.py'`.

For focused Go tests, for example:

```sh
go test ./internal/config
go test ./internal/cli -run 'TestKotlin|TestLanguageDeveloperContract'
```

`make test-race` runs Go's race detector. Use `make check-tools` for executable discovery and `make install-tools-help`
for optional tooling guidance. Integration prerequisites are listed below. Installing
or running the CLI does not require the SDKs for every supported language.

## Where to make changes

| Path                                                                             | Responsibility                                                        |
| -------------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| [cmd/gh-flarebyte](cmd/gh-flarebyte)                                             | Process entry point and runtime metadata                              |
| [internal/config](internal/config)                                               | Literal config parsing, defaults, validation                          |
| [internal/cli](internal/cli)                                                     | Command wiring, tool execution, reports, repository and release flows |
| [internal/cli/language_contract_test.go](internal/cli/language_contract_test.go) | Shared output, flag, and coverage policies across languages           |
| [e2e](e2e) and [fixtures](e2e/fixtures)                                          | Repository checks, smoke tests, and opt-in real-toolchain suites      |
| [script](script)                                                                 | Release preflight and its Python tests                                |
| [doc/design-meta](doc/design-meta)                                               | Authored inputs for generated design documentation                    |

Commands enter through `cli.Run` and Cobra, load and validate `.gh-flarebyte.cue`,
then dispatch to repository operations or a language adapter. The adapters use shared
execution, output, coverage, checksum, and artifact-staging helpers. For a language
change, keep help, config validation, README examples, and the shared contract tests
consistent; add real-toolchain coverage in the corresponding fixture when needed.

[Design notes](doc/design/gh-flarebyte.md) are generated from
[app.flyb.cue](doc/design-meta/app.flyb.cue) and its example inputs. Keep design
tables in `doc/design-meta/examples/` as CSV whenever practical, and reference
them from the manifest with `filepath` and `format-csv=table`. After editing the
authored inputs, validate the CSV tables against their document schemas and
regenerate the report with Flyb installed.

```sh
flyb lint documents --config doc/design-meta/app.flyb.cue
gh flarebyte doc
```

Use `gh flarebyte meta` to refresh code metadata.

## Makefile shortcuts

- `make build-go` builds the local CLI binary at `.e2e-bin/gh-flarebyte`.
- `make biome-deps` installs the local Biome version from `bun.lock`.
- `make check-tools` reports executable availability, including the local Biome and the installed `jscpd` used by `gh flarebyte cc`.

## Optional integrations

`gh flarebyte e2e` always runs the default tests, including the Dart stub.
Enable any real-toolchain suite by setting its environment variable to `1`.

```sh
GH_FLAREBYTE_SWIFT_E2E=1 gh flarebyte e2e
```

| Variable                      | Prerequisites                                                  |
| ----------------------------- | -------------------------------------------------------------- |
| `GH_FLAREBYTE_PYTHON_E2E`     | uv and Python 3                                                |
| `GH_FLAREBYTE_RUST_E2E`       | Cargo, rustfmt, Clippy, cargo-llvm-cov, and llvm-tools-preview |
| `GH_FLAREBYTE_SWIFT_E2E`      | Swift 6+ and its SDK                                           |
| `GH_FLAREBYTE_TYPESCRIPT_E2E` | Node 24+, npm, and Bun 1.3.6+                                  |
| `GH_FLAREBYTE_KOTLIN_E2E`     | JDK 21 and the Gradle wrapper's locked dependencies            |

## CI coverage budget

The compatibility workflow runs on pull requests, pushes to `main`, and manual dispatch.
Each PR or push runs **five test jobs** and an aggregate gate on `ubuntu-24.04`.
Go tests run once in the core job, including the shared contracts for all seven
languages. The core job also runs the Python release-preflight unit tests.

| Check                       | Toolchain                          |
| --------------------------- | ---------------------------------- |
| Swift integration           | Runner's default Swift toolchain   |
| Rust and Kotlin integration | Stable Rust and JDK 21 with Gradle |
| Python integration          | Python 3.12 with uv                |
| TypeScript integration      | npm/tsx library and native Bun CLI |
| Core Go and default E2E     | Go from `go.mod` and the Dart stub |

Each integration job enables its fixtures and runs `e2e` with the checkout
binary. Release scenarios are simulated.
The Kotlin jobs cache Gradle downloads by platform and fixture build inputs.
The Swift fixture reports CLI command timings and runs its direct and transitive
dependency checks sequentially in separate fixture directories.
A final `CI passed` job depends on every CI job and fails unless all dependencies
succeed. When adding a CI job, also add its job ID to
`ci-passed.needs`. Keep manual release jobs outside this workflow.
Test CLI builds omit optional Go VCS stamping, checkout credentials are not persisted,
and repository permissions remain read-only.
All workflow actions are pinned to full commit SHAs, with their original version or
branch noted in comments. Updating an action requires verifying and updating its SHA.

## Branch protection checks

Follow [the setup order](README.md#default-branch-protection): commit and verify
`CI passed` before enabling the rulesets. Test ruleset changes in a disposable
repository, never by relaxing protection on the working repository. Verify a
passing PR, a blocked failing PR, admin PR-only CI bypass, and rejection of direct
and force pushes. Disable the admin exception to verify admins must pass CI too.
The default branch cannot be deleted even without this feature, so a rejected
default-branch deletion alone does not prove the deletion rule works; inspect
that rule in the remote ruleset as well.

Use `gh flarebyte test`, `gh flarebyte e2e`, and `gh flarebyte lint` for local
checks. Ruleset adapters and command tests mock GitHub; running these checks does
not enable protection or mutate remote repositories. Keep the Actions source
binding and separate CI-only bypass intact when changing the implementation.

## Manual GitHub releases

`.github/workflows/release.yml` runs only through **Actions → Manual release → Run workflow**.
Select the default branch; there are no version or draft inputs. Bump and commit
`tags.version` in `main.project.yaml` before starting a new release. The preflight reads
that version through `.gh-flarebyte.cue`'s `release.versionSource`, just like the CLI,
and adds the configured tag prefix automatically.
The workflow must first be present on the default branch to appear in the Actions UI.
Release builds use the supported Go patch version pinned in the workflow.
Both release jobs run on `ubuntu-24.04`. The Go build cross-compiles the
macOS arm64 binary and builds the Linux amd64 binary on the same runner.
The module's minimum Go version remains in `go.mod`. The release workflow
verifies Ruff's wheel against the committed hashes in
[requirements-release.txt](.github/requirements-release.txt).

The workflow runs these stages in order:

1. Run the release-preflight unit tests, resolve the version from the configured file,
   and check that the configured tag and visible GitHub releases do not already exist.
2. Run lint, unit tests, and E2E tests against the checkout binary, along with
   the repository JSON checks. Any failure blocks the release.
3. Build the configured CLI targets and checksums through `gh-flarebyte build`.
4. Transfer those artifacts to a separate publishing job, recheck the resolved version,
   tested commit, and availability, then verify checksums and unique asset filenames.
   Reserve a new tag at the tested SHA and publish the release using that tag.
   An existing tag cannot be overwritten.

The workflow publishes immediately after all checks pass; it does not create a draft.
An existing tag, published release, or draft visible to the publishing token blocks reuse of that version.
The final availability check uses the publishing job's credentials so it can also see
draft releases. API authentication, rate-limit, and network failures stop the workflow;
they are never interpreted as an unused version. If publication leaves a tag or partial
draft, inspect it manually before retrying; the workflow does not overwrite existing releases.

This repository publishes GitHub Release binaries and checksums. It does not publish
to PyPI, crates.io, or another package registry. Builds use the existing release policy;
the manual workflow currently requires generated release notes, artifacts, and checksums.
Only the publishing job has `contents: write`, checkout credentials are not retained,
and concurrent release attempts are serialized. These two manual jobs are separate from
the five automatic test jobs and their aggregate gate and add no jobs to pull-request or push runs.

The standard-library Python preflight can also be run read-only locally with Python 3.11+:

```sh
python3 script/release_preflight.py --repository flarebyte/gh-flarebyte
python3 -m unittest discover -s script -p 'test_*.py'
```

Set `GH_TOKEN` or `GITHUB_TOKEN` to inspect private or draft releases permitted by that
token. Without a token, only public API data is checked. The script never creates a tag,
release, or upload; publication is a separate, final workflow step.
The preflight connects only to `https://api.github.com` and rejects redirects and other
API hosts; this repository's manual release workflow targets GitHub.com.

## Baldrick Reserve

[The Arrow manifest](sync.gh-arrow.cue) maps the shared repository organisation
tests, Thoth pipelines, reusable Flyb schemas, and PR readiness script. The
gh-flarebyte-specific schemas are maintained in this repository. Use
`make reserve-check` to check for drift and `make reserve-sync` to apply updates. Edit shared files
in Baldrick Reserve. Arrow uses the mapped Reserve checkout when configured,
or the GitHub default branch otherwise. When shared files are still on a
Reserve feature branch, map a local checkout of that branch in `~/.gh-arrow`.
See [Arrow's mapping documentation](https://github.com/flarebyte/gh-arrow#usage).

Run `./ready.sh` from a feature checkout with the Flarebyte extension and Flyb
installed and a local `main` or `origin/main` for comparison. The readiness script
lints the design inputs against their schemas before regenerating the report.
