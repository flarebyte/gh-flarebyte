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

Run these commands from the repository root:

```sh
make build-go
.e2e-bin/gh-flarebyte --help
.e2e-bin/gh-flarebyte config validate
```

Use `.e2e-bin/gh-flarebyte` to run the current checkout. The Makefile builds there;
`gh flarebyte` invokes whichever version is installed as a GitHub CLI extension.
Builds use repository-local Go caches. Developer commands inherit their caller's
environment, so keep those cache paths when running checks:

```sh
export GOCACHE="$PWD/.gocache"
export GOMODCACHE="$PWD/.gomodcache"
make e2e-deps
make test
make lint
python3 -m unittest discover -s script -p 'test_*.py'
```

`make e2e-deps` installs locked Bun dependencies for Biome. Go may download module
dependencies when building or testing. `make test` runs the Go suite and the
Python repository, smoke, and stub tests. Real language integrations are opt-in. `make lint` runs Go vet and
Biome. `make format` formats Go and Biome-managed files; `make review` formats before
running tests and lint. For focused Go tests, for example:

```sh
go test ./internal/config
go test ./internal/cli -run 'TestKotlin|TestLanguageDeveloperContract'
```

`make coverage` runs configured coverage checks; `make test-race` runs Go's race
detector. Use `make check-tools` for executable discovery and `make install-tools-help`
for optional tooling guidance. Integration prerequisites are listed below. Installing
or running the CLI does not require the SDKs for every supported language.

## Where to make changes

| Path | Responsibility |
|---|---|
| [cmd/gh-flarebyte](cmd/gh-flarebyte) | Process entry point and runtime metadata |
| [internal/config](internal/config) | Literal config parsing, defaults, validation |
| [internal/cli](internal/cli) | Command wiring, tool execution, reports, repository and release flows |
| [internal/cli/language_contract_test.go](internal/cli/language_contract_test.go) | Shared output, flag, and coverage policies across languages |
| [e2e](e2e) and [fixtures](e2e/fixtures) | Repository checks, smoke tests, and opt-in real-toolchain suites |
| [script](script) | Release preflight and its Python tests |
| [doc/design-meta](doc/design-meta) | Authored inputs for generated design documentation |

Commands enter through `cli.Run` and Cobra, load and validate `.gh-flarebyte.cue`,
then dispatch to repository operations or a language adapter. The adapters use shared
execution, output, coverage, checksum, and artifact-staging helpers. For a language
change, keep help, config validation, README examples, and the shared contract tests
consistent; add real-toolchain coverage in the corresponding fixture when needed.

[Design notes](doc/design/gh-flarebyte.md) are generated from
[app.flyb.cue](doc/design-meta/app.flyb.cue) and its example inputs. Change the authored inputs
and use `make doc-design` (requires `flyb`) to validate and regenerate them. Do not
hand-edit generated Markdown. `make thoth-meta` refreshes code metadata with `thoth`.

## Makefile shortcuts

- `make build-go` builds the local CLI binary at `.e2e-bin/gh-flarebyte`.
- `make release` runs `.e2e-bin/gh-flarebyte release` (it depends on `build-go`).
- `GH_FLAREBYTE_FAKE_RELEASE=1 make release` runs the release flow in fake mode (no GitHub mutation).
- `make review` finishes formatting before running tests and lint, including with `make -j`.
- `make e2e` runs the Python repository, smoke, and stub suites. Real-toolchain suites are opt-in.
- `gh flarebyte e2e` also runs the Python suite. Use `make test-repo-organisation`
  for the shared repository checks alone.
- `make test-dart-e2e` runs the Dart stub fixture alone.
- `make test-integrations` runs all real Python, Rust, Swift, TypeScript, and Kotlin fixtures; these remain opt-in.
- `make e2e-deps` installs dependencies from `bun.lock`; formatting and lint use the locked local Biome.
- The legacy `*-dart` shortcuts and `review-dart` follow the root `.gh-flarebyte.cue`; they do not select Dart. This repository configures Go.
- `make check-tools` reports executable availability; `biome` checks the local installation and `npx` is the launcher used for jscpd.
- `make doc-decision` is a legacy target whose generation script is currently absent.
- `make test-python-e2e` runs the real uv fixture (requires uv and an installed Python 3; may download dependencies).
- `make test-rust-e2e` runs the real Rust workspace fixture (requires Cargo, rustfmt, Clippy, cargo-llvm-cov, and llvm-tools-preview; may access crates.io).
- `make test-swift-e2e` runs the real SwiftPM fixture (requires Swift 6+ and its SDK).
- `make test-kotlin-e2e` runs the real Kotlin/JVM Gradle library and CLI fixture (requires JDK 21; downloads pinned Gradle and locked dependencies).
- `make test-typescript-e2e` runs the real TypeScript library and CLI fixture (requires Node 24+, npm, and Bun 1.3.6+ and may download locked dependencies).

## CI coverage budget

The compatibility workflow runs on pull requests, pushes to `main`, and manual dispatch.
There are **8 jobs per PR/push: 6 macOS and 2 Linux**, within the budget of at most 8.
Go tests run once in the core job, including the shared contracts for all seven languages.
The core job also runs the Python release-preflight unit tests.

| Checks | macOS arm64 | Linux amd64 | Jobs |
|---|---|---|---|
| Swift integration | Xcode 16.2 (`macos-15`) and 27.2 (`xcode-27`) | Swift 6.2.4 | 3 |
| Rust and Kotlin integration | Stable Rust; JDK 21 / Gradle JVM | Stable Rust; JDK 21 / Gradle JVM | 2 |
| Python integration | Python 3.12 with uv | — | 1 |
| TypeScript integration | npm/tsx library and native Bun CLI | — | 1 |
| Core Go and default E2E | Go from `go.mod`; includes Dart stub tests | — | 1 |
| **Total** | **6** | **2** | **8** |

`.github/workflows/ci.yml` owns all eight combinations, including Swift. Each integration job runs the
existing Makefile fixture with simulated releases. Dart currently has stub coverage;
this matrix does not claim real Dart SDK integration. Swift Intel macOS, Linux arm64,
and a full OS/toolchain cross-product are outside this routine CI selection.
The count measures platform/toolchain jobs; each job contains multiple assertions.
The Kotlin jobs cache Gradle downloads by platform and fixture build inputs.
The Swift fixture reports CLI command timings and runs its direct and transitive
dependency checks concurrently in separate fixture directories.
A final `CI passed` job depends on every CI job and fails unless all dependencies
succeed, including matrix jobs. When adding a CI job, also add its job ID to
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

The workflow runs these stages in order:

1. Run the release-preflight unit tests, resolve the version from the configured file,
   and check that the configured tag and visible GitHub releases do not already exist.
2. Run `make lint test`. Any failure blocks the release.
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
the eight automatic compatibility jobs and add no jobs to pull-request or push runs.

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
tests, Thoth pipelines, and PR readiness script. Use `make reserve-check` to
check for drift and `make reserve-sync` to apply updates. Edit shared files
in Baldrick Reserve. Arrow uses the mapped Reserve checkout when configured,
or the GitHub default branch otherwise. When shared files are still on a
Reserve feature branch, map a local checkout of that branch in `~/.gh-arrow`.
See [Arrow's mapping documentation](https://github.com/flarebyte/gh-arrow#usage).

Run `./ready.sh` from a feature checkout with the Flarebyte extension installed
and a local `main` or `origin/main` for comparison.
