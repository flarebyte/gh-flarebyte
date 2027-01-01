# Cross-language build metadata generation

Architectural proposal for embedding and exposing release metadata across language toolchains.

## 01 Scope and current behaviour

### Baseline

#### Proposal status and baseline

This proposal covers CLI applications and libraries built with Go, Rust, TypeScript/Node.js, Dart, Python, Swift and Kotlin, including future build adapters that can embed the same contract. The proposed commands, configuration and wire format require implementation and compatibility review.

The current Go bootstrap defines default build values in `internal/buildinfo` and passes linker flags from the build path. The extension's own `--version` returns text by default and `--version --json` returns the existing Go-oriented object. Bare `gh flarebyte version` compares configured, main-branch and published versions. The build command already dispatches by language and selects targets through each adapter. The CLI release path and the manual GitHub workflow both build artifacts, while the manual workflow already pins the checkout and tag to the preflight commit.

## 02 Public contract

### 01 Wire format and types

#### One artifact identity

Participating CLIs print one JSON object to stdout with `--version` and exit successfully. Libraries expose an equivalent typed value through an idiomatic API such as Go `BuildInfo()`, Python `build_info()` or TypeScript `buildInfo`. Frontends serialize the embedded value without Git, CI access or runtime metadata files. The extension retains its current `--version` and `--version --json` behaviour during adoption. Migration of its own interface requires an explicit compatibility decision.

| Field | Release value |
| --- | --- |
| version | Semantic version from the existing release configuration, without a tag prefix |
| commit | Full lowercase Git object ID for the original source commit, 40 hex digits for SHA-1 or 64 for SHA-256 |
| date | UTC timestamp with second precision, in the form `YYYY-MM-DDTHH:MM:SSZ` |
| target | Object with `model`, `os`, `arch` and `runtime` |

The target describes the published artifact. The build host runs the toolchain and the runtime host runs or installs the result. Neither substitutes for the artifact target. A native binary or precompiled native library has exact OS and architecture. A runtime distribution names its execution runtime and constrains OS or architecture only when required by its packaging. A source distribution uses `source` and records ecosystem or platform constraints where applicable. For runtime and source artifacts, null OS or architecture denotes an unconstrained axis. Null runtime denotes no applicable runtime identifier. Use the existing normalized target names where available, such as `linux` and `amd64`.

A development fallback uses `version: "dev"` and can leave unavailable commit or date values null. If the intended target is unavailable, its model is `unknown` and its other target fields are null. Release validation rejects the development marker, missing commit or date, and unknown targets.

#### Typed contract

```ts
export type ArtifactTarget =
  | { model: "native"; os: string; arch: string; runtime: string | null }
  | { model: "runtime"; os: string | null; arch: string | null; runtime: string }
  | { model: "source"; os: string | null; arch: string | null; runtime: string | null };

export type UnknownTarget = {
  model: "unknown";
  os: null;
  arch: null;
  runtime: null;
};

export type ReleaseBuildInfo = {
  version: string;
  commit: string;
  date: string;
  target: ArtifactTarget;
};

export type DevelopmentBuildInfo = {
  version: "dev";
  commit: string | null;
  date: string | null;
  target: ArtifactTarget | UnknownTarget;
};

// Validate SemVer, full commit IDs, and UTC timestamps at the resolution boundary.
export type BuildInfo = ReleaseBuildInfo | DevelopmentBuildInfo;

export const nativeBuildInfo = {
  version: "1.2.3",
  commit: "0123456789abcdef0123456789abcdef01234567",
  date: "2027-01-01T10:00:00Z",
  target: { model: "native", os: "linux", arch: "amd64", runtime: null },
} satisfies ReleaseBuildInfo;

export const nodeBuildInfo = {
  ...nativeBuildInfo,
  target: { model: "runtime", os: null, arch: null, runtime: "node" },
} satisfies ReleaseBuildInfo;

export const sourceBuildInfo = {
  ...nativeBuildInfo,
  target: { model: "source", os: null, arch: null, runtime: "python" },
} satisfies ReleaseBuildInfo;

export const developmentBuildInfo = {
  version: "dev",
  commit: null,
  date: null,
  target: { model: "unknown", os: null, arch: null, runtime: null },
} satisfies DevelopmentBuildInfo;
```

### 02 Artifact examples

#### Development fallback example

```json
{
  "version": "dev",
  "commit": null,
  "date": null,
  "target": {
    "model": "unknown",
    "os": null,
    "arch": null,
    "runtime": null
  }
}
```

#### Native artifact example

```json
{
  "version": "1.2.3",
  "commit": "0123456789abcdef0123456789abcdef01234567",
  "date": "2027-01-01T10:00:00Z",
  "target": {
    "model": "native",
    "os": "linux",
    "arch": "amd64",
    "runtime": null
  }
}
```

#### Portable runtime artifact example

```json
{
  "version": "1.2.3",
  "commit": "0123456789abcdef0123456789abcdef01234567",
  "date": "2027-01-01T10:00:00Z",
  "target": {
    "model": "runtime",
    "os": null,
    "arch": null,
    "runtime": "node"
  }
}
```

#### Source distribution example

```json
{
  "version": "1.2.3",
  "commit": "0123456789abcdef0123456789abcdef01234567",
  "date": "2027-01-01T10:00:00Z",
  "target": {
    "model": "source",
    "os": null,
    "arch": null,
    "runtime": "python"
  }
}
```

## 03 Commands and metadata resolution

### Resolution workflow

#### Inputs and precedence

- `gh flarebyte version generate --commit <full-id> [--date <utc-time>] [--target <target>]` resolves one artifact and writes its metadata source without building, publishing or changing Git refs. The standalone command takes an explicit commit unless CI mode supplies it. It works from an unpacked source tree when config and metadata inputs are available.
- `gh flarebyte build --generate-version [--target <target>]` uses the same resolver and generator and accepts the same commit, date and CI overrides. Without a target filter, it generates separately for each artifact in the existing build plan. A standalone request with multiple distinct native targets requires `--target`. A single configured native target or a portable artifact can be selected without ambiguity.
- Reuse the existing resolver for exactly one of `release.version` or `release.versionSource`. Historical rebuilds read this configuration from the source being rebuilt and pass that source's commit explicitly. The release tag remains the configured prefix plus the resolved version. If a package manager also declares a version, release validation checks that it agrees with the resolved version.
- In build mode, an explicit commit takes precedence. Otherwise use the verified CI checkout commit or, for a local Git checkout, the full HEAD commit. When Git is available in release orchestration, verify that the commit matches the source being built and fail on tracked source changes or other unversioned build inputs. Syntax validation alone cannot prove checkout identity in an exported tree. A release using an export requires trusted source provenance.
- Resolve date from an explicit `--date`, then the selected commit's committer timestamp when available, then the build clock. Normalize to UTC seconds and reject malformed explicit values. Resolve the fallback clock once per invocation. For repeatable rebuilds without Git, pass the original timestamp explicitly. A future `SOURCE_DATE_EPOCH` adapter can supply that input.
- A proposed opt-in `--github-actions` adapter reads the workflow's source commit when the workflow has identified it explicitly, or uses `GITHUB_SHA` when it matches the checked-out source. CI must account for synthetic pull-request merge commits. A requested CI mode fails on missing or inconsistent context. The generic resolver accepts explicit fields from any provider.

## 04 Generation and release orchestration

### Build workflow

#### Resolution, rendering and publication

1. Resolve and validate a typed record from config, target selection, source identity and date. The generator receives this record and a selected language template. It produces byte-identical output for identical inputs and template versions. It has no Git, clock or provider dependency and escapes string literals through the language adapter.
2. Render a dedicated native source file. A proposed `build.versionInfo.path` identifies a repository-relative destination. Otherwise the adapter chooses a path within the selected package or module. Resolve the layout before generation and reject ambiguous package selection, path escapes and symlink escapes. Write atomically and refuse to overwrite authored files.
3. Keep the stable API in authored code. Prefer a generated module plus an idiomatic development fallback. Where parallel definitions cannot coexist, replace a compatible default file in the isolated build tree. Independent generation can update a generator-owned ignored file in the checkout. It rejects a tracked destination. Generated release metadata may travel in a published package or archive while Git retains the authored template or fallback.
4. Both the CLI release workflow and the manual GitHub workflow resolve provenance before building and call the same build-generation path for participating artifacts. Use per-artifact staging or an equivalent toolchain overlay. Parallel builds cannot write the same generated file. Release packaging verifies the embedded identity before creating tags or publishing assets. The tag and artifact commit identify the same original source.
5. The build flag enables generation for an individual build. A proposed `build.versionInfo.enabled` setting enables the same path for that project's ordinary builds and artifact releases. An opted-in release fails if generation, inclusion or validation fails. Workflows that publish artifacts through a registry outside the GitHub release command must perform the same verification before publication. Metadata-only GitHub releases keep their existing behaviour.

## 05 Ecosystem adoption

### Language adapters

#### Candidate source locations and packaging checks

Paths below are adapter defaults to validate against real project layouts. Package discovery, fallback mechanics and verification commands belong to the adapter. Each consumes the same resolved record.

| Language | Candidate generated source | Packaging and development questions |
| --- | --- | --- |
| Go | `internal/buildinfo/build_info_generated.go` or configured public package | Stage or overlay for each GOOS/GOARCH. Keep the Go linker path for existing callers during migration. A module fetched from a Git tag uses the authored fallback unless its distribution process can ship generated source separately. |
| Rust | `src/build_info_generated.rs` in the selected crate | Include the generated module in a staged crate and verify the packaged file list. A Cargo hook may use `OUT_DIR` as an adapter detail if normal builds still work without Flarebyte. [Cargo build scripts](https://doc.rust-lang.org/cargo/reference/build-scripts.html) |
| TypeScript / Node.js | `src/build-info.generated.ts` in the selected package | Compile or bundle the module and verify the packed npm payload. A portable Node package uses runtime metadata. A packaged native executable uses its concrete target. |
| Dart | `lib/src/build_info_generated.dart` | Verify a staged pub package and its exported API. The current Flarebyte Dart adapter validates libraries and does not attach Dart artifacts to GitHub releases. Registry publishing remains a separate workflow. |
| Python | `src/<package>/_build_info_generated.py` for a discovered src layout | Check the wheel and sdist independently. A downstream wheel built from the sdist must consume the included metadata without Git. Treat native wheels and pure Python wheels according to their actual compatibility constraints. [Python package formats](https://packaging.python.org/en/latest/discussions/package-formats/) |
| Swift | `Sources/<target>/BuildInfo.generated.swift` | Use the selected SwiftPM target layout. For Git-tag source consumers, verify the normal fallback path. Investigate a staged source distribution or prebuilt binary package where release metadata must be included. [SwiftPM package description](https://docs.swift.org/package-manager/PackageDescription/PackageDescription.html) |
| Kotlin | `build/generated/sources/buildInfo/main/kotlin/<package>/BuildInfo.kt` | Wire the Gradle source set and verify the JAR or JVM distribution. A portable JVM artifact records `jvm` as its runtime. Verify sources publication independently when enabled. |

Git-backed source distribution is an explicit rollout gate. Publishing an unmodified source tag alone cannot ship a file deliberately absent from Git. Until an adapter can prove a generated package or equivalent release embedding path, the tagged source uses its development fallback and that path is outside the metadata-required release rollout.

## 06 Validation and rollout

### Rollout gates

#### Acceptance criteria and decisions to confirm

- Test the resolver separately for config versions, full commit IDs, timestamp precedence, local and CI inputs, multiple targets and missing values. Test the renderer with fixed inputs, escaped string literals and byte comparisons. Validate the published JSON contract across representative languages. Validate SemVer and actual calendar dates in the resolver as well as checking the document shape.
- Verify native binaries and libraries on a matching runner or through an artifact inspection method that proves the compiled value. Install or unpack portable artifacts and check the embedded API without Git, CI environment or the source checkout. Independently verify artifact targets, package file inclusion and matching tag/commit/version. Reject a release when these checks fail.
- Compare tracked source before and after builds, including failure and parallel-target cases. Verify rollback or disposal of staging inputs and confirm that a normal development checkout builds without generated files.
- Start with one native executable and one portable package to prove the shared resolver and staging contract. Before expanding, confirm module discovery and path overrides, downstream distribution policy, naming and fallback per ecosystem, cross-target validation, and the extension's own version-output migration. Multi-architecture artifacts with a single binary spanning several architectures need a separate target representation decision.

