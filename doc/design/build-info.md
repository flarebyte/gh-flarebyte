# Cross-language build metadata generation

Architectural proposal for embedding and exposing release metadata across language toolchains.

## 01 Scope and current behaviour

### 01 Baseline

#### Proposal status and baseline

This proposal covers CLI applications and libraries built with Go, Rust, TypeScript/Node.js, Dart, Python, Swift and Kotlin, including future build adapters that can embed the same contract. The proposed commands, configuration and wire format require implementation and compatibility review.

The current Go bootstrap defines default build values in `internal/buildinfo` and passes linker flags from the build path. The extension's own `--version` returns text by default and `--version --json` returns the existing Go-oriented object. Bare `gh flarebyte version` compares configured, main-branch and published versions. The build command already dispatches by language and selects targets through each adapter. The CLI release path and the manual GitHub workflow both build artifacts, while the manual workflow already pins the checkout and tag to the preflight commit.

### 02 Compatibility requirements

#### Existing behaviour to preserve

Generation is additive. Projects with their current configuration and commands continue to use their existing build and release paths. Omitting `build.versionInfo` keeps artifact releases on their existing path. Turning on the release setting affects artifact releases only. An ordinary `build` still works without provenance flags, including on a dirty development checkout or in an exported tree wherever the current adapter supports it. Apply the stricter metadata checks only to explicit generation and opted-in artifact releases.

Adapters adopt generation independently. An explicit generation request for an unsupported language or mode fails before building or writing files. Other modes of that adapter remain available through the existing command.

#### Compatibility by surface

| surface | what_to_preserve |
| --- | --- |
| Extension version output | Keep `gh flarebyte --version` as plain text and `--version --json` with the existing `version`, `commitId`, `date`, `os`, `arch` and `goVersion` fields. Keep existing error handling for `--json` alone. Bare `version` continues comparing the configured version, main and the latest release, with existing success and failure behaviour. Add `version generate` as a child command. |
| Go bootstrap and legacy build identity | Preserve the `make build-go` bootstrap, its `VERSION`, `COMMIT`, `BUILD_DATE` and `GO_VERSION` inputs, linker injection, and developer defaults. Ordinary Go builds retain their existing abbreviated commit and build timestamp behaviour. The full commit and preferred commit timestamp are properties of the new contract. |
| Configuration and build flags | Keep existing configurations valid, including literal release versions and YAML, JSON and supported TOML version sources. Preserve Cargo workspace version inheritance and the existing rejection of dynamic Python versions. Keep `--target`, `--output-dir`, package and entry-point selection, `runTests`, dependency locks, CGO settings and existing platform restrictions. Metadata generation does not add targets, toolchain support or tests to the selected build. |
| Artifact layout | Preserve existing artifact names, target suffix and subdirectory rules, archive formats, checksums and configured output paths. Keep GitHub CLI installable binary names. Keep release assets fresh and preserve the absence of release assets in verification-only library modes. Generation files are confined to staging or explicitly selected ignored output paths. |
| CLI release | Keep configured version and tag prefixes, duplicate-tag rejection, draft handling, notes modes, `--notes-file` override, `includeArtifacts`, `includeChecksums` and the existing usage, build and publication exit categories. A metadata-only release still runs its existing build or verification path. It does not need a generated artifact. Use internal digests for verification when required even if the public checksum asset is disabled. |
| Manual GitHub release | Keep manual default-branch dispatch, the tested checkout and version preflight, configured asset set, and the separate verification and publication jobs. Opted-in builds reuse the verified commit and existing artifact directory. Retry reuse is limited to verified build artifacts and never relaxes refusal to overwrite an existing tag or release. |

#### Existing build modes by language

| language | supported_modes |
| --- | --- |
| Go | Binary builds produce configured target executables and archives. Library mode compiles and optionally tests packages without release assets. |
| Rust | Binary builds retain their configured target support and packaging. Package mode produces fresh `.crate` files with Cargo verification. Library mode verifies without release assets. |
| TypeScript / Node.js | Library type verification emits no assets. CLI builds keep the current native macOS/Linux standalone targets, explicit entry point and npm lockfile workflow. Portable npm distribution is a future adapter case. |
| Dart | Library builds run pub get, analysis and optional tests. GitHub releases require `includeArtifacts: false`. |
| Python | Package builds produce a wheel and sdist with the existing uv workflow and reject `--target`. Native wheel matrices remain outside existing support. |
| Swift | SwiftPM retains native macOS/Linux executable packaging and library verification without release assets. |
| Kotlin | JVM CLI distributions retain launch scripts and dependency JARs. Library verification stays artifact-free, and platform target flags remain unsupported. |

## 02 Public contract

### 01 Wire format and types

#### One artifact identity

Participating CLIs print one JSON object to stdout with `--version` and exit successfully. Libraries expose an equivalent typed value through an idiomatic API such as Go `BuildInfo()`, Python `build_info()` or TypeScript `buildInfo`. Frontends serialize the embedded value without Git, CI access or runtime metadata files. The extension retains its current `--version` and `--version --json` behaviour during adoption. Migration of its own interface requires an explicit compatibility decision.

The target describes the published artifact. The build host runs the toolchain and the runtime host runs or installs the result. Neither substitutes for the artifact target. A native binary or precompiled native library has exact OS and architecture. A runtime distribution names its execution runtime and constrains OS or architecture only when required by its packaging. A source distribution uses `source` and records ecosystem or platform constraints where applicable. For runtime and source artifacts, null OS or architecture denotes an unconstrained axis. Null runtime denotes no applicable runtime identifier. Use the existing normalized target names where available, such as `linux` and `amd64`.

A development fallback uses `version: "dev"` and can leave unavailable commit or date values null. If the intended target is unavailable, its model is `unknown` and its other target fields are null. Release validation rejects the development marker, missing commit or date, and unknown targets.

#### Release metadata fields

| field | release_value |
| --- | --- |
| version | Semantic version from the existing release configuration, without a tag prefix |
| commit | Full lowercase Git object ID for the original source commit, 40 hex digits for SHA-1 or 64 for SHA-256 |
| date | UTC timestamp with second precision, in the form `YYYY-MM-DDTHH:MM:SSZ` |
| target | Object with `model`, `os`, `arch` and `runtime` |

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

```text
gh flarebyte version generate --commit <full-id> [--date <utc-time>] [--target <target>]
gh flarebyte build --generate-version --commit <full-id> [--date <utc-time>] [--target <target>]
```

- Both commands require one commit source: `--commit` or the proposed opt-in `--github-actions` adapter. Reject supplying both, supplying neither, or using these build options without `--generate-version`. Reject abbreviated IDs and ref names. The manual GitHub release already knows the preflight commit and should pass it via `--commit`. The adapter reads `GITHUB_SHA` and verifies it against the checkout. CI must choose the intended source explicitly when a workflow runs against a synthetic merge commit. Alternative CI providers can pass their verified commit with `--commit`.
- With Git available, require the selected commit to match the checkout and reject tracked edits or unversioned files that feed the package. Pass a different commit by first checking out or exporting that revision. Ignore generated output only when the build replaces it in its own staging area. For a source export, accept explicit metadata offline. A release from an export also needs trusted evidence tying the export to that commit. The generator cannot establish this from a full-length ID alone.
- `--date` is optional in a checkout with a readable commit timestamp. An explicit UTC date overrides the selected commit's committer timestamp. A standalone generation or local build can fall back to one clock reading per invocation. Release orchestration requires an explicit date when the commit timestamp is unavailable. It records the resolved date with the release inputs so retries and historical rebuilds can reuse it. Reject invalid dates instead of falling back. A future `SOURCE_DATE_EPOCH` adapter can supply the explicit date.
- Reuse the existing resolver for exactly one of `release.version` or `release.versionSource` from the selected source tree. Keep the configured prefix plus the resolved version as the release tag. If a package manager also declares a version, verify that it agrees with the resolved version before publication.
- The standalone command resolves one artifact and writes its metadata source without building, publishing or changing Git refs. If several targets are eligible, require `--target`. Build uses the adapter's existing target selection and generates a record for every selected artifact. A target selection unsupported by an adapter is a usage error.

## 04 Generation and release orchestration

### Build workflow

#### Resolution, rendering and publication

1. Resolve and validate a typed record from config, target selection, source identity and date. The generator receives this record and a selected language template. It produces byte-identical output for identical inputs and template versions. It has no Git, clock or provider dependency and escapes string literals through the language adapter.
2. Render a dedicated native source file. A proposed `build.versionInfo.path` identifies a repository-relative destination. Otherwise the adapter chooses a path within the selected package or module. Resolve the layout before generation and reject ambiguous package selection, path escapes and symlink escapes. Write atomically and refuse to overwrite authored files.
3. Keep the stable API in authored code. Prefer a generated module plus an idiomatic development fallback. Where parallel definitions cannot coexist, replace a compatible default file in the isolated build tree. Independent generation can update a generator-owned ignored file in the checkout. It rejects a tracked destination. Generated release metadata may travel in a published package or archive while Git retains the authored template or fallback.
4. The CLI release and the manual GitHub workflow resolve and freeze commit, version and date before building. Use per-artifact staging or an equivalent toolchain overlay. Parallel builds cannot write the same generated file. Verify the embedded record in each fresh artifact, bind the verification to its checksum, and publish only that verified set. The publish job rechecks the transferred checksums and the selected source before creating the tag. A failed verification prevents publication. A retry may reuse verified bytes only if their checksums and frozen inputs still match.
5. `--generate-version` enables generation for an individual build. A proposed `build.versionInfo.enabled` setting opts the project into generation for artifact releases, which supply the frozen commit and date internally. Ordinary builds without the flag remain available for local development. Registry workflows call the same generation and verification path before publishing. Metadata-only GitHub releases keep their existing behaviour.

## 05 Ecosystem adoption

### Language adapters

#### Candidate source locations and packaging checks

Paths below are adapter defaults to validate against real project layouts. Package discovery, fallback mechanics and verification commands belong to the adapter. Each consumes the same resolved record.

Git-backed source distribution is an explicit rollout gate. Publishing an unmodified source tag alone cannot ship a file deliberately absent from Git. Until an adapter can prove a generated package or equivalent release embedding path, the tagged source uses its development fallback and that path is outside the metadata-required release rollout. A consumer building from a published source archive inherits that archive's source identity. Emitting metadata about a new downstream artifact requires an explicit generation step using the inherited version, commit and date with the new target.

#### Candidate source paths and packaging checks

| language | source_path | verification_and_packaging |
| --- | --- | --- |
| Go | `internal/buildinfo/build_info_generated.go` or configured public package | Stage or overlay for each GOOS/GOARCH. Keep the Go linker path for existing callers during migration. A module fetched from a Git tag uses the authored fallback unless its distribution process can ship generated source separately. |
| Rust | `src/build_info_generated.rs` in the selected crate | Include the generated module in a staged crate and verify the packaged file list. A Cargo hook may use `OUT_DIR` as an adapter detail if normal builds still work without Flarebyte. [Cargo build scripts](https://doc.rust-lang.org/cargo/reference/build-scripts.html) |
| TypeScript / Node.js | `src/build-info.generated.ts` in the selected package | Compile or bundle the module and verify the packed npm payload. A portable Node package uses runtime metadata. A packaged native executable uses its concrete target. |
| Dart | `lib/src/build_info_generated.dart` | Verify a staged pub package and its exported API. The current Flarebyte Dart adapter validates libraries and does not attach Dart artifacts to GitHub releases. Registry publishing remains a separate workflow. |
| Python | `src/<package>/_build_info_generated.py` for a discovered src layout | Generate first-party wheel and sdist records separately. A wheel built downstream from the sdist must consume the included metadata without Git. Check the first-party wheel's target against its compatibility constraints. [Python package formats](https://packaging.python.org/en/latest/discussions/package-formats/) |
| Swift | `Sources/<target>/BuildInfo.generated.swift` | Use the selected SwiftPM target layout. For Git-tag source consumers, verify the normal fallback path. Investigate a staged source distribution or prebuilt binary package where release metadata must be included. [SwiftPM package description](https://docs.swift.org/package-manager/PackageDescription/PackageDescription.html) |
| Kotlin | `build/generated/sources/buildInfo/main/kotlin/<package>/BuildInfo.kt` | Wire the Gradle source set and verify the JAR or JVM distribution. A portable JVM artifact records `jvm` as its runtime. Verify sources publication independently when enabled. |

## 06 Validation and rollout

### Rollout gates

#### Acceptance criteria and decisions to confirm

- Test the resolver separately for config versions, full commit IDs, timestamp precedence, local and CI inputs, multiple targets and missing values. Test the renderer with fixed inputs, escaped string literals and byte comparisons. Validate the published JSON contract across representative languages. Validate SemVer and actual calendar dates in the resolver as well as checking the document shape.
- Verify native binaries and libraries on a matching runner or through an artifact inspection method that proves the compiled value. Install or unpack portable artifacts and check the embedded API without Git, CI environment or the source checkout. Independently verify artifact targets, package file inclusion and matching tag/commit/version. Reject a release when these checks fail.
- Compare tracked source before and after builds, including failure and parallel-target cases. Verify rollback or disposal of staging inputs and confirm that a normal development checkout builds without generated files.
- Run the existing version, build, release, reconfiguration and language contract tests with no metadata opt-in. Re-run opted-in cases with the same target selection, package inputs, public outputs and artifact layout. Cover a metadata-only release, disabled public checksums and an unsupported generation request. Verify the legacy version outputs independently of the new JSON contract.
- Start with one native executable and one portable package to prove the shared resolver and staging contract. Confirm how each adapter identifies its package and output files, protects generation paths, validates the resulting artifact, and detects native compatibility constraints. Treat unrepresentable targets, such as a universal native binary, as unsupported for metadata-required releases until the contract defines them.
- Decide the extension's version-output migration before changing its public flags. The JSON schema defines the first shared wire contract. Add fields or target variants only after reviewing compatibility for existing readers and generated library APIs. The proposal does not add a wire format version field.

