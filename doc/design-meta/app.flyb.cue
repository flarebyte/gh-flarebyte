package flyb

source: "gh-flarebyte"
name:   "gh-flarebyte"
modules: ["core"]

schemasByExtension: {
	".build-info.json":              "schemas/build-info.schema.json"
	".build-artifacts.csv":           "schemas/build-artifacts.schema.json"
	".command-exit-codes.csv":        "schemas/command-exit-codes.schema.json"
	".command-feedback.csv":          "schemas/command-feedback.schema.json"
	".command-flags.csv":             "schemas/command-flags.schema.json"
	".command-matrix.csv":            "schemas/command-matrix.schema.json"
	".command-success.csv":           "schemas/command-success.schema.json"
	".config-fields.csv":             "schemas/config-fields.schema.json"
	".gh-repo-edit.csv":              "schemas/gh-repo-edit.schema.json"
	".label-matrix.csv":              "schemas/github-command-matrix.schema.json"
	".release-matrix.csv":            "schemas/github-command-matrix.schema.json"
	".release-version-resolution.csv":"schemas/release-version-resolution.schema.json"
}

reports: [{
	title:       "gh-flarebyte Design Notes"
	filepath:    "../design/gh-flarebyte.md"
	description: "Repository sync model for the flarebyte GitHub CLI extension."
	sections: [{
		title:       "01 Overview"
		description: "What the extension manages and why the repo-local CUE file exists."
		sections: [{
			title:       "01 Intent"
			description: "Why the checked-in config file exists."
			notes: [
				"project.summary",
			]
		}, {
			title:       "02 Scope"
			description: "The operational boundary for the extension."
			notes: [
				"project.scope",
			]
		}]
	}, {
		title:       "02 Configuration"
		description: "Canonical repo configuration and the field map used for sync."
		sections: [{
			title:       "01 Config Example"
			description: "The repo-local `.gh-flarebyte.cue` file."
			notes: [
				"repo.config.example",
			]
		}, {
			title:       "02 Field Map"
			description: "How config fields map onto GitHub sync targets and extension-local automation settings."
			notes: [
				"repo.config.fields",
			]
		}, {
			title:       "03 Topics"
			description: "Repository topics are a flat sync target in the cue config."
			notes: [
				"repo.topics.config",
			]
		}, {
			title:       "04 Labels"
			description: "Repository labels have their own structured sync shape in the cue config."
			notes: [
				"repo.labels.config",
			]
		}, {
			title:       "05 Build"
			description: "Build language selection for gh flarebyte build."
			notes: [
				"repo.build.config",
			]
		}, {
			title:       "06 Release"
			description: "Release publication settings for gh flarebyte release."
			notes: [
				"repo.release.config",
			]
		}, {
			title:       "07 Sync Types"
			description: "TypeScript shapes for the sync contract."
			notes: [
				"sync.types",
			]
		}, {
			title:       "08 Config Coverage"
			description: "Additional gh repo edit settings that are now modeled in the cue sync config."
			notes: [
				"repo.config.coverage",
			]
		}]
	}, {
		title:       "03 Commands"
		description: "User-facing extension commands and the config-driven sync path."
		sections: [{
			title:       "01 Command Matrix"
			description: "User-facing extension actions and their purpose."
			notes: [
				"command.matrix",
			]
		}, {
			title:       "02 Command Flows"
			description: "TypeScript examples that show the intended command sequences."
			notes: [
				"command.flows",
			]
		}, {
			title:       "03 Flags"
			description: "CLI flags supported by the current command surface."
			notes: [
				"command.flags",
			]
		}, {
			title:       "04 Automation"
			description: "Which flags are safe for scripts and which are explicit safety gates."
			notes: [
				"command.automation",
			]
		}, {
			title:       "05 Guidance And Errors"
			description: "Current usage guidance and error feedback."
			notes: [
				"command.feedback",
			]
		}, {
			title:       "06 Success Output"
			description: "Current success messages and output policies."
			notes: [
				"command.success",
			]
		}, {
			title:       "07 Exit Codes"
			description: "Stable process exit behavior for humans, scripts, and CI."
			notes: [
				"command.exitcodes",
			]
		}, {
			title:       "08 Structured Output"
			description: "Machine-readable JSON output shapes for script-friendly commands."
			notes: [
				"command.audit.json",
				"command.repos.mine.json",
			]
		}, {
			title:       "09 Version"
			description: "How the root CLI version flag exposes embedded build metadata."
			notes: [
				"command.version.policy",
				"command.version",
			]
		}, {
			title:       "10 Build"
			description: "How build orchestration is driven from config."
			notes: [
				"command.build.artifacts",
				"command.build",
			]
		}, {
			title:       "11 Release"
			description: "How release publication is driven from config."
			notes: [
				"command.release",
				"command.release.version",
			]
		}, {
			title:       "12 Init"
			description: "What repo bootstrap does."
			notes: [
				"command.init",
			]
		}, {
			title:       "13 Update"
			description: "What reconciliation from cue config means."
			notes: [
				"command.update",
			]
		}, {
			title:       "14 Audit"
			description: "What read-only drift checking means."
			notes: [
				"command.audit",
			]
		}, {
			title:       "15 Repos Mine"
			description: "What repository discovery returns."
			notes: [
				"command.repos.mine",
			]
		}, {
			title:       "16 GitHub Flags"
			description: "The existing `gh repo edit` knobs that `gh flarebyte repo update` applies from config."
			notes: [
				"gh.repo.edit.flags",
			]
		}]
	}, {
		title:       "04 Existing GitHub Behaviour"
		description: "GitHub behaviors and command shapes that are examples of the external system, not new extension commands."
		sections: [{
			title:       "01 Labels"
			description: "Label lifecycle and bulk label conventions that the extension synchronizes from cue config."
			notes: [
				"label.matrix",
			]
		}, {
			title:       "02 Releases"
			description: "Release creation and publication flows that remain existing gh behavior."
			notes: [
				"release.matrix",
			]
		}, {
			title:       "03 Search"
			description: "Search and content discovery shapes that are examples of current GitHub usage."
			notes: [
				"search.query",
			]
		}]
	}, {
		title:       "05 Discovery"
		description: "Repo discovery for the 'repos mine' workflow, shown as an existing GitHub capability."
		sections: [{
			title:       "01 Repos Mine"
			description: "How the extension discovers repositories the user contributes to by leaning on existing GitHub data."
			notes: [
				"repo.discovery",
			]
		}]
	}, {
		title:       "06 Current Limitations"
		description: "Boundaries enforced by the current implementation."
		sections: [{
			title:       "01 Supported Boundaries"
			description: "Unsupported features and automation requirements."
			notes: [
				"project.open-questions",
			]
		}]
	}]
}, {
	title:       "Cross-language build metadata generation"
	filepath:    "../design/build-info.md"
	description: "Architectural proposal for embedding and exposing release metadata across language toolchains."
	sections: [{
		title: "01 Scope and current behaviour"
		sections: [{
			title: "01 Baseline"
			notes: ["build-info.scope"]
		}, {
			title: "02 Compatibility requirements"
			notes: ["build-info.compatibility"]
		}]
	}, {
		title: "02 Public contract"
		sections: [{
			title: "01 Wire format and types"
			notes: ["build-info.contract", "build-info.types"]
		}, {
			title: "02 Artifact examples"
			notes: ["build-info.native", "build-info.runtime", "build-info.source", "build-info.dev"]
		}]
	}, {
		title: "03 Commands and metadata resolution"
		sections: [{title: "Resolution workflow", notes: ["build-info.resolution"]}]
	}, {
		title: "04 Generation and release orchestration"
		sections: [{title: "Build workflow", notes: ["build-info.generation"]}]
	}, {
		title: "05 Ecosystem adoption"
		sections: [{title: "Language adapters", notes: ["build-info.ecosystems"]}]
	}, {
		title: "06 Validation and rollout"
		sections: [{title: "Rollout gates", notes: ["build-info.validation"]}]
	}]
}]

notes: [
	{
		name: "build-info.scope"
		title: "Proposal status and baseline"
		markdown: """
			This proposal covers CLI applications and libraries built with Go, Rust, TypeScript/Node.js, Dart, Python, Swift and Kotlin, including future build adapters that can embed the same contract. The proposed commands, configuration and wire format require implementation and compatibility review.

			The current Go bootstrap defines default build values in `internal/buildinfo` and passes linker flags from the build path. The extension's own `--version` returns text by default and `--version --json` returns the existing Go-oriented object. Bare `gh flarebyte version` compares configured, main-branch and published versions. The build command already dispatches by language and selects targets through each adapter. The CLI release path and the manual GitHub workflow both build artifacts, while the manual workflow already pins the checkout and tag to the preflight commit.
			"""
	},
	{
		name: "build-info.compatibility"
		title: "Existing behaviour to preserve"
		markdown: """
			Generation is additive. Projects with their current configuration and commands continue to use their existing build and release paths. Omitting `build.versionInfo` keeps artifact releases on their existing path. Turning on the release setting affects artifact releases only. An ordinary `build` still works without provenance flags, including on a dirty development checkout or in an exported tree wherever the current adapter supports it. Apply the stricter metadata checks only to explicit generation and opted-in artifact releases.

			| Surface | Compatibility requirement |
			| --- | --- |
			| Extension version output | Keep `gh flarebyte --version` as plain text and `--version --json` with the existing `version`, `commitId`, `date`, `os`, `arch` and `goVersion` fields. Keep existing error handling for `--json` alone. Bare `version` continues comparing the configured version, main and the latest release, with existing success and failure behaviour. Add `version generate` as a child command. |
			| Go bootstrap and legacy build identity | Preserve the `make build-go` bootstrap, its `VERSION`, `COMMIT`, `BUILD_DATE` and `GO_VERSION` inputs, linker injection, and developer defaults. Ordinary Go builds retain their existing abbreviated commit and build timestamp behaviour. The full commit and preferred commit timestamp are properties of the new contract. |
			| Configuration and build flags | Keep existing configurations valid, including literal release versions and YAML, JSON and supported TOML version sources. Preserve Cargo workspace version inheritance and the existing rejection of dynamic Python versions. Keep `--target`, `--output-dir`, package and entry-point selection, `runTests`, dependency locks, CGO settings and existing platform restrictions. Metadata generation does not add targets, toolchain support or tests to the selected build. |
			| Artifact layout | Preserve existing artifact names, target suffix and subdirectory rules, archive formats, checksums and configured output paths. Keep GitHub CLI installable binary names. Keep release assets fresh and preserve the absence of release assets in verification-only library modes. Generation files are confined to staging or explicitly selected ignored output paths. |
			| CLI release | Keep configured version and tag prefixes, duplicate-tag rejection, draft handling, notes modes, `--notes-file` override, `includeArtifacts`, `includeChecksums` and the existing usage, build and publication exit categories. A metadata-only release still runs its existing build or verification path. It does not need a generated artifact. Use internal digests for verification when required even if the public checksum asset is disabled. |
			| Manual GitHub release | Keep manual default-branch dispatch, the tested checkout and version preflight, configured asset set, and the separate verification and publication jobs. Opted-in builds reuse the verified commit and existing artifact directory. Retry reuse is limited to verified build artifacts and never relaxes refusal to overwrite an existing tag or release. |

			| Language | Existing build modes and results retained |
			| --- | --- |
			| Go | Binary builds produce configured target executables and archives. Library mode compiles and optionally tests packages without release assets. |
			| Rust | Binary builds retain their configured target support and packaging. Package mode produces fresh `.crate` files with Cargo verification. Library mode verifies without release assets. |
			| TypeScript / Node.js | Library type verification emits no assets. CLI builds keep the current native macOS/Linux standalone targets, explicit entry point and npm lockfile workflow. Portable npm distribution is a future adapter case. |
			| Dart | Library builds run pub get, analysis and optional tests. GitHub releases require `includeArtifacts: false`. |
			| Python | Package builds produce a wheel and sdist with the existing uv workflow and reject `--target`. Native wheel matrices remain outside existing support. |
			| Swift | SwiftPM retains native macOS/Linux executable packaging and library verification without release assets. |
			| Kotlin | JVM CLI distributions retain launch scripts and dependency JARs. Library verification stays artifact-free, and platform target flags remain unsupported. |

			Adapters adopt generation independently. An explicit generation request for an unsupported language or mode fails before building or writing files. Other modes of that adapter remain available through the existing command.
			"""
	},
	{
		name: "build-info.contract"
		title: "One artifact identity"
		markdown: """
			Participating CLIs print one JSON object to stdout with `--version` and exit successfully. Libraries expose an equivalent typed value through an idiomatic API such as Go `BuildInfo()`, Python `build_info()` or TypeScript `buildInfo`. Frontends serialize the embedded value without Git, CI access or runtime metadata files. The extension retains its current `--version` and `--version --json` behaviour during adoption. Migration of its own interface requires an explicit compatibility decision.

			| Field | Release value |
			| --- | --- |
			| version | Semantic version from the existing release configuration, without a tag prefix |
			| commit | Full lowercase Git object ID for the original source commit, 40 hex digits for SHA-1 or 64 for SHA-256 |
			| date | UTC timestamp with second precision, in the form `YYYY-MM-DDTHH:MM:SSZ` |
			| target | Object with `model`, `os`, `arch` and `runtime` |

			The target describes the published artifact. The build host runs the toolchain and the runtime host runs or installs the result. Neither substitutes for the artifact target. A native binary or precompiled native library has exact OS and architecture. A runtime distribution names its execution runtime and constrains OS or architecture only when required by its packaging. A source distribution uses `source` and records ecosystem or platform constraints where applicable. For runtime and source artifacts, null OS or architecture denotes an unconstrained axis. Null runtime denotes no applicable runtime identifier. Use the existing normalized target names where available, such as `linux` and `amd64`.

			A development fallback uses `version: "dev"` and can leave unavailable commit or date values null. If the intended target is unavailable, its model is `unknown` and its other target fields are null. Release validation rejects the development marker, missing commit or date, and unknown targets.
			"""
	},
	{
		name: "build-info.types"
		title: "Typed contract"
		filepath: "examples/build-info.ts"
	},
	{
		name: "build-info.native"
		title: "Native artifact example"
		filepath: "examples/native.build-info.json"
	},
	{
		name: "build-info.runtime"
		title: "Portable runtime artifact example"
		filepath: "examples/runtime.build-info.json"
	},
	{
		name: "build-info.source"
		title: "Source distribution example"
		filepath: "examples/source.build-info.json"
	},
	{
		name: "build-info.dev"
		title: "Development fallback example"
		filepath: "examples/dev.build-info.json"
	},
	{
		name: "build-info.resolution"
		title: "Inputs and precedence"
		markdown: """
			```text
			gh flarebyte version generate --commit <full-id> [--date <utc-time>] [--target <target>]
			gh flarebyte build --generate-version --commit <full-id> [--date <utc-time>] [--target <target>]
			```

			- Both commands require one commit source: `--commit` or the proposed opt-in `--github-actions` adapter. Reject supplying both, supplying neither, or using these build options without `--generate-version`. Reject abbreviated IDs and ref names. The manual GitHub release already knows the preflight commit and should pass it via `--commit`. The adapter reads `GITHUB_SHA` and verifies it against the checkout. CI must choose the intended source explicitly when a workflow runs against a synthetic merge commit. Alternative CI providers can pass their verified commit with `--commit`.
			- With Git available, require the selected commit to match the checkout and reject tracked edits or unversioned files that feed the package. Pass a different commit by first checking out or exporting that revision. Ignore generated output only when the build replaces it in its own staging area. For a source export, accept explicit metadata offline. A release from an export also needs trusted evidence tying the export to that commit. The generator cannot establish this from a full-length ID alone.
			- `--date` is optional in a checkout with a readable commit timestamp. An explicit UTC date overrides the selected commit's committer timestamp. A standalone generation or local build can fall back to one clock reading per invocation. Release orchestration requires an explicit date when the commit timestamp is unavailable. It records the resolved date with the release inputs so retries and historical rebuilds can reuse it. Reject invalid dates instead of falling back. A future `SOURCE_DATE_EPOCH` adapter can supply the explicit date.
			- Reuse the existing resolver for exactly one of `release.version` or `release.versionSource` from the selected source tree. Keep the configured prefix plus the resolved version as the release tag. If a package manager also declares a version, verify that it agrees with the resolved version before publication.
			- The standalone command resolves one artifact and writes its metadata source without building, publishing or changing Git refs. If several targets are eligible, require `--target`. Build uses the adapter's existing target selection and generates a record for every selected artifact. A target selection unsupported by an adapter is a usage error.
			"""
	},
	{
		name: "build-info.generation"
		title: "Resolution, rendering and publication"
		markdown: """
			1. Resolve and validate a typed record from config, target selection, source identity and date. The generator receives this record and a selected language template. It produces byte-identical output for identical inputs and template versions. It has no Git, clock or provider dependency and escapes string literals through the language adapter.
			2. Render a dedicated native source file. A proposed `build.versionInfo.path` identifies a repository-relative destination. Otherwise the adapter chooses a path within the selected package or module. Resolve the layout before generation and reject ambiguous package selection, path escapes and symlink escapes. Write atomically and refuse to overwrite authored files.
			3. Keep the stable API in authored code. Prefer a generated module plus an idiomatic development fallback. Where parallel definitions cannot coexist, replace a compatible default file in the isolated build tree. Independent generation can update a generator-owned ignored file in the checkout. It rejects a tracked destination. Generated release metadata may travel in a published package or archive while Git retains the authored template or fallback.
			4. The CLI release and the manual GitHub workflow resolve and freeze commit, version and date before building. Use per-artifact staging or an equivalent toolchain overlay. Parallel builds cannot write the same generated file. Verify the embedded record in each fresh artifact, bind the verification to its checksum, and publish only that verified set. The publish job rechecks the transferred checksums and the selected source before creating the tag. A failed verification prevents publication. A retry may reuse verified bytes only if their checksums and frozen inputs still match.
			5. `--generate-version` enables generation for an individual build. A proposed `build.versionInfo.enabled` setting opts the project into generation for artifact releases, which supply the frozen commit and date internally. Ordinary builds without the flag remain available for local development. Registry workflows call the same generation and verification path before publishing. Metadata-only GitHub releases keep their existing behaviour.
			"""
	},
	{
		name: "build-info.ecosystems"
		title: "Candidate source locations and packaging checks"
		markdown: """
			Paths below are adapter defaults to validate against real project layouts. Package discovery, fallback mechanics and verification commands belong to the adapter. Each consumes the same resolved record.

			| Language | Candidate generated source | Packaging and development questions |
			| --- | --- | --- |
			| Go | `internal/buildinfo/build_info_generated.go` or configured public package | Stage or overlay for each GOOS/GOARCH. Keep the Go linker path for existing callers during migration. A module fetched from a Git tag uses the authored fallback unless its distribution process can ship generated source separately. |
			| Rust | `src/build_info_generated.rs` in the selected crate | Include the generated module in a staged crate and verify the packaged file list. A Cargo hook may use `OUT_DIR` as an adapter detail if normal builds still work without Flarebyte. [Cargo build scripts](https://doc.rust-lang.org/cargo/reference/build-scripts.html) |
			| TypeScript / Node.js | `src/build-info.generated.ts` in the selected package | Compile or bundle the module and verify the packed npm payload. A portable Node package uses runtime metadata. A packaged native executable uses its concrete target. |
			| Dart | `lib/src/build_info_generated.dart` | Verify a staged pub package and its exported API. The current Flarebyte Dart adapter validates libraries and does not attach Dart artifacts to GitHub releases. Registry publishing remains a separate workflow. |
			| Python | `src/<package>/_build_info_generated.py` for a discovered src layout | Generate first-party wheel and sdist records separately. A wheel built downstream from the sdist must consume the included metadata without Git. Check the first-party wheel's target against its compatibility constraints. [Python package formats](https://packaging.python.org/en/latest/discussions/package-formats/) |
			| Swift | `Sources/<target>/BuildInfo.generated.swift` | Use the selected SwiftPM target layout. For Git-tag source consumers, verify the normal fallback path. Investigate a staged source distribution or prebuilt binary package where release metadata must be included. [SwiftPM package description](https://docs.swift.org/package-manager/PackageDescription/PackageDescription.html) |
			| Kotlin | `build/generated/sources/buildInfo/main/kotlin/<package>/BuildInfo.kt` | Wire the Gradle source set and verify the JAR or JVM distribution. A portable JVM artifact records `jvm` as its runtime. Verify sources publication independently when enabled. |

			Git-backed source distribution is an explicit rollout gate. Publishing an unmodified source tag alone cannot ship a file deliberately absent from Git. Until an adapter can prove a generated package or equivalent release embedding path, the tagged source uses its development fallback and that path is outside the metadata-required release rollout. A consumer building from a published source archive inherits that archive's source identity. Emitting metadata about a new downstream artifact requires an explicit generation step using the inherited version, commit and date with the new target.
			"""
	},
	{
		name: "build-info.validation"
		title: "Acceptance criteria and decisions to confirm"
		markdown: """
			- Test the resolver separately for config versions, full commit IDs, timestamp precedence, local and CI inputs, multiple targets and missing values. Test the renderer with fixed inputs, escaped string literals and byte comparisons. Validate the published JSON contract across representative languages. Validate SemVer and actual calendar dates in the resolver as well as checking the document shape.
			- Verify native binaries and libraries on a matching runner or through an artifact inspection method that proves the compiled value. Install or unpack portable artifacts and check the embedded API without Git, CI environment or the source checkout. Independently verify artifact targets, package file inclusion and matching tag/commit/version. Reject a release when these checks fail.
			- Compare tracked source before and after builds, including failure and parallel-target cases. Verify rollback or disposal of staging inputs and confirm that a normal development checkout builds without generated files.
			- Run the existing version, build, release, reconfiguration and language contract tests with no metadata opt-in. Re-run opted-in cases with the same target selection, package inputs, public outputs and artifact layout. Cover a metadata-only release, disabled public checksums and an unsupported generation request. Verify the legacy version outputs independently of the new JSON contract.
			- Start with one native executable and one portable package to prove the shared resolver and staging contract. Confirm how each adapter identifies its package and output files, protects generation paths, validates the resulting artifact, and detects native compatibility constraints. Treat unrepresentable targets, such as a universal native binary, as unsupported for metadata-required releases until the contract defines them.
			- Decide the extension's version-output migration before changing its public flags. The JSON schema defines the first shared wire contract. Add fields or target variants only after reviewing compatibility for existing readers and generated library APIs. The proposal does not add a wire format version field.
			"""
	},
	{
		name:     "project.summary"
		title:    "Project Summary"
		markdown: "Flarebyte's `gh` extension manages GitHub repository state from a checked-in `.gh-flarebyte.cue` file so repo metadata, topics, labels, and repo settings can be synchronized deterministically. The same file also carries top-level `build` and `release` blocks that drive local extension commands. `gh flarebyte repo update` applies the config-driven `gh repo edit` changes."
		labels:   ["overview", "summary", "sync"]
	},
	{
		name:     "project.scope"
		title:    "Project Scope"
		markdown: """
			The extension is centered on repo bootstrap, reconciliation, audit, repository discovery, build, and release. Topics are flat strings, labels are structured objects, repo-edit mutations are applied by `gh flarebyte repo update` rather than by manually repeating `gh repo edit` flags, and build and release automation remain extension-local configuration rather than GitHub repository state.

			See the [cross-language build metadata proposal](build-info.md) for the proposed generation and artifact identity contract.
			"""
		labels:   ["scope", "sync", "config"]
	},
	{
		name:     "repo.config.example"
		title:    "Spec Config Example"
		filepath: "examples/.gh-flarebyte.cue"
		labels:   ["cue", "configuration", "spec"]
	},
	{
		name:     "repo.config.fields"
		title:    "Config Sync Field Map"
		filepath: "examples/design.config-fields.csv"
		arguments: ["format-csv=table"]
		labels:   ["csv", "configuration", "sync"]
	},
	{
		name:     "repo.build.config"
		title:    "Build Config"
		markdown: "Build orchestration uses the shared top-level `build` block. Go supports binary and library modes; Dart supports library validation; Python 3 with uv supports package mode; Rust with Cargo supports binary/library/package modes; Swift 6+ with SwiftPM supports library verification and native macOS/Linux binary builds. Kotlin/JVM with Gradle supports library verification and platform-independent CLI distributions containing launch scripts and dependency JARs; targets and mainPackage are rejected. TypeScript with npm and Node supports library type verification without assets and native macOS/Linux CLI binaries from an explicit mainPackage source entry point. Swift uses existing configuration fields, executable product names, and exact root target names or ./... for build selection. Python package builds produce a wheel and source distribution via `uv build --no-sources`, reuse outputDir/checksumFile/runTests, and reject target matrices and --target. All Python developer tools run through `uv run --locked` with a repository-local pyproject.toml and uv.lock. Python version selection and tool rules remain in pyproject.toml and optional .python-version. Go binary mode writes per-target binaries and archives with SHA-256 checksums; library mode compiles configured packages and optionally runs tests without binary artifacts. Go library --target maps to GOOS/GOARCH validation. Isolated Python build dependencies are resolved separately from uv.lock; pin them in build-system.requires for repeatable builds."
		labels:   ["configuration", "build", "spec"]
	},
	{
		name:     "repo.release.config"
		title:    "Release Config"
		markdown: "Release publication uses the shared top-level `release` block for tag prefix, version, artifact policy, and notes. Set exactly one of release.version or release.versionSource. A literal version must be a semantic version. YAML reads a version line and JSON reads a top-level version; TOML reads Python static [project].version or Rust Cargo package.version including workspace inheritance under the same semantic-version rule. Virtual Rust workspaces require a member manifest as versionSource. Dynamic Python versions are rejected. Python, Rust, Swift, TypeScript, and Kotlin releases stage only artifacts and optional checksums returned by the fresh build into artifactDir, preserving relative paths and avoiding stale assets. Dart releases require includeArtifacts=false. No PyPI or crates.io publishing or native Python wheel matrix is included."
		labels:   ["configuration", "release", "spec"]
	},
	{
		name:     "repo.topics.config"
		title:    "Topic Sync"
		markdown: "Topics are kept as a flat string list in the cue config and synchronized as the complete desired repository topics set. If applying the config would delete remote topics, `gh flarebyte repo update` fails unless the user explicitly confirms deletions."
		labels:   ["configuration", "topics", "spec"]
	},
	{
		name:     "repo.labels.config"
		title:    "Label Sync"
		markdown: "Labels use a structured list of objects in the cue config so name, color, and description can be reconciled separately from repository topics. The config represents the complete desired label set; labels missing from config are treated as deletions and require explicit confirmation before update. Because labels are keyed by name, renaming a label is modeled explicitly as delete-plus-create."
		labels:   ["configuration", "labels", "spec"]
	},
	{
		name:     "repo.config.coverage"
		title:    "Additional Config Coverage"
		markdown: "Update and audit enforce description, defaultBranch, homepage, visibility, template, topics, labels, and four explicitly set feature flags: mergeCommit, rebaseMerge, squashMerge, and deleteBranchOnMerge. Other repository.features keys are accepted in configuration but are not applied or audited."
		labels:   ["configuration", "coverage", "existing-gh"]
	},
	{
		name:     "sync.types"
		title:    "Sync Types"
		filepath: "examples/sync.ts"
		labels:   ["typescript", "sync", "spec"]
	},
	{
		name:     "command.matrix"
		title:    "Extension Command Matrix"
		filepath: "examples/design.command-matrix.csv"
		arguments: ["format-csv=table"]
		labels:   ["csv", "commands", "spec"]
	},
	{
		name:     "command.flows"
		title:    "Extension Command Flows"
		filepath: "examples/command-flows.ts"
		labels:   ["typescript", "commands", "spec"]
	},
	{
		name:     "command.flags"
		title:    "Extension Command Flags"
		filepath: "examples/design.command-flags.csv"
		arguments: ["format-csv=table"]
		labels:   ["csv", "commands", "flags", "spec"]
	},
	{
		name:     "command.automation"
		title:    "Automation Policy"
		markdown: "Flags marked `script-friendly` are intended for repeatable local scripts and CI jobs. Flags marked `safety-gate` exist to make destructive or high-consequence changes explicit. In practice, `gh flarebyte repo update` fails in unattended runs when deletions or visibility changes are detected unless the corresponding safety flag is passed deliberately."
		labels:   ["commands", "flags", "automation", "spec"]
	},
	{
		name:     "command.feedback"
		title:    "Guidance And Error Feedback"
		filepath: "examples/design.command-feedback.csv"
		arguments: ["format-csv=table"]
		labels:   ["commands", "ux", "errors", "spec"]
	},
	{
		name:     "command.success"
		title:    "Success Output"
		filepath: "examples/design.command-success.csv"
		arguments: ["format-csv=table"]
		labels:   ["commands", "ux", "success", "spec"]
	},
	{
		name:     "command.release.version"
		title:    "Release Version Resolution"
		filepath: "examples/design.release-version-resolution.csv"
		arguments: ["format-csv=table"]
		labels:   ["commands", "release", "version", "spec"]
	},
	{
		name:     "command.exitcodes"
		title:    "Command Exit Codes"
		filepath: "examples/design.command-exit-codes.csv"
		arguments: ["format-csv=table"]
		labels:   ["commands", "exit-codes", "spec"]
	},
	{
		name:     "command.audit.json"
		title:    "Audit JSON Output"
		filepath: "examples/audit-output.ts"
		labels:   ["commands", "audit", "json", "typescript", "spec"]
	},
	{
		name:     "command.repos.mine.json"
		title:    "Repos Mine JSON Output"
		filepath: "examples/repos-mine-output.ts"
		labels:   ["commands", "discovery", "json", "typescript", "spec"]
	},
	{
		name:     "command.version.policy"
		title:    "Version Output Policy"
		markdown: "The root `gh flarebyte --version` command prints concise human-readable plain text by default. When `--json` is passed alongside `--version`, it emits machine-readable JSON using the documented version metadata shape. This keeps the default friendly for humans while making automation explicit and stable."
		labels:   ["commands", "version", "policy", "spec"]
	},
	{
		name:     "command.version"
		title:    "Version Output"
		filepath: "examples/version-output.ts"
		labels:   ["commands", "version", "typescript", "spec"]
	},
	{
		name:     "command.build.artifacts"
		title:    "Build Artifact Rules"
		filepath: "examples/design.build-artifacts.csv"
		arguments: ["format-csv=table"]
		labels:   ["commands", "build", "artifacts", "spec"]
	},
	{
		name:     "command.build"
		title:    "Build Command"
		markdown: "Build from the shared build block: Go binary/library, Dart library, Python package, Rust binary/library/package, Swift binary/library, TypeScript library/binary CLI, or Kotlin JVM library/binary CLI. Kotlin uses a committed Gradle wrapper and root dependency lockfile with strict locking. One root Kotlin/JVM project is supported. ktlintFormat formats; ktlintCheck plus production/test compilation with warnings as errors lints. Tests validate fresh Gradle JUnit XML; coverage reads JaCoCo production LINE counters and applies shared thresholds. Library builds assemble without release assets; CLI builds package application distZip with launch scripts and dependency JARs as repo-version.zip plus checksums. Both modes honor runTests. Reports and build outputs use isolated temporary directories. mainPackage, targets, --target, and artifactTargetSuffix are rejected. JVM CLI distributions require Java; native executables, bundled runtimes, multi-project/composite builds, Android, Multiplatform, and registry publishing are excluded. TypeScript requires a committed package-lock.json and uses npm ci with lifecycle scripts disabled. Project-local Biome and tsc run through Node. npm test uses Node with tsx and fresh JUnit reports. c8 wraps npm test for source-mapped LCOV coverage including unimported production sources at zero coverage. Optional e2e and script sections select independent Bun TypeScript or Python 3 execution. Source roots default to e2e and script; dependency roots default to the repository root and may be isolated in the source folder. Bun supports locked Bun or npm dependencies; Python optionally uses locked uv dependencies. Without dependencies blocks no installation occurs. Bun e2e validates fresh JUnit; Python uses unittest discovery. Empty suites fail. Scripts forward arguments and child exit status without shell interpolation. TypeScript library verification has no entry point or targets and emits no artifacts. CLI builds require an explicit source entry point and match the native Bun host, using existing executable archives and checksum policies. Workspaces, project references, Windows, cross-compilation, npm packaging and npm publication are unsupported. Go targets use os-arch strings; Unix archives use tar.gz and Windows zip with .exe binaries. Go library builds compile package patterns and optionally test. Dart libraries run pub get/analyze and optional tests. Python package builds validate Python 3 and the lockfile, optionally run pytest, then build a wheel and source distribution in a fresh temporary directory and copy them to outputDir with SHA-256 checksums. --output-dir relocates artifacts and checksums. Python test, format, lint, and cov use pytest JUnit XML, Ruff, and coverage.py JSON with shared output and threshold fields. Go binary builds embed version, commitId, date, and runtime metadata for --version and --version --json. Failures identify the target or mode and failing step. Python, Rust, and Swift failures preserve stdout and stderr diagnostics. Swift requires Package.swift and Package.resolved for remote dependencies, enforcing resolved versions without updates. It formats owned files with swift format, lints strictly and compiles test targets with warnings as errors, tests XCTest serial output and Swift Testing JSON schema 0, and measures production line coverage through fresh LLVM JSON exports. Optional build tests run the whole package on the host. Binary builds discover release paths with --show-bin-path and reject resource bundles and package-built shared libraries. Cross-compilation, Windows, Xcode apps, registry publishing, signing, and notarization are unsupported. Swift versions use the shared YAML/JSON sources. Rust commands resolve dependencies with --locked, test the workspace including doctests, format with rustfmt, lint with Clippy and warnings denied, and measure line coverage with cargo-llvm-cov LCOV. Custom Rust harnesses require summary output. Stable Rust coverage excludes doctests and dependency/generated sources. Rust library/package selection uses ./... for all workspace members or exact crate names; binary selection uses mainPackage as a manifest directory and the sole binary or package.default-run. Rust target names map to GNU Linux, Apple Darwin, and MSVC Windows triples; installed target components and linkers are required. Optional build tests execute on the compiler host. Rust packaging keeps verification enabled and copies only fresh .crate files; binary packaging reuses the Go artifact policy and discovers executable paths through Cargo compiler JSON."
		labels:   ["commands", "build", "spec"]
	},
	{
		name:     "command.release"
		title:    "Release Command"
		markdown: "Build first, then publish a GitHub release using the shared release policy. Use the configured literal version or resolve a YAML version line or JSON top-level version or TOML Python project.version or Rust Cargo package.version with workspace inheritance, derive tagPrefix + version, and fail if the tag exists. includeArtifacts controls uploads; includeChecksums controls the manifest. Python, Rust, Swift, TypeScript, and Kotlin assets come only from the current build and are staged into artifactDir without scanning for stale distributions. notes-file requires releaseNotesFilePath during config validation; --notes-file overrides that configured path. --draft creates a draft release. Failures distinguish build, version/tag, and publication steps."
		labels:   ["commands", "release", "spec"]
	},
	{
		name:     "command.init"
		title:    "Init Command"
		markdown: "Create .gh-flarebyte.cue in the working directory with imported GitHub repository metadata when available and Go build/release defaults. Generated configs enable default-branch protection. If metadata cannot be read, print a warning and use defaults. An existing file is rejected unless --overwrite is passed. Init writes local configuration only; repo update performs remote mutations. Success reports the created path, whether metadata was imported, and asks the maintainer to verify CI passed on a pull request before running repo update."
		labels:   ["commands", "init", "spec"]
	},
	{
		name:     "command.update"
		title:    "Update Command"
		markdown: "Load local configuration and GitHub state, compute the settings/topics/labels update plan, and check visibility and deletion gates before applying changes. Visibility changes require --accept-visibility-change-consequences; topic, label, or managed branch-ruleset deletions require --confirm-deletions. Settings, topics, labels, and configured branch rulesets are applied sequentially. Two reserved rulesets require PRs with zero approvals and CI passed from GitHub Actions while blocking force pushes/deletion. Admin CI bypass is PR-only and defaults true. Omitted branchProtection leaves rules unmanaged; enabled false removes only managed rulesets. Commit and verify the aggregate workflow before applying protection; the CLI does not inspect workflows. Ruleset writes are reread to verify convergence. The command stops on the first remote error without rollback. Success reports settings changes and configured topic/label counts; failures report the cause and available partial-progress context."
		labels:   ["commands", "update", "spec"]
	},
	{
		name:     "command.audit"
		title:    "Audit Command"
		markdown: "Compare local configuration with GitHub without changing remote state. Plain output reports the number of differences and suggests repo update, or states that no drift was found. --json emits the repository, drift count, and individual diffs. Exit status is 0 for no drift and 3 when drift exists. When branchProtection is configured, compare managed ruleset targets, activation, rules, required check/source, and bypass. Failed reads are errors rather than missing rules."
		labels:   ["commands", "audit", "spec"]
	},
	{
		name:     "command.repos.mine"
		title:    "Repos Mine Command"
		markdown: "List repositories the authenticated user contributes to in the organization required by --org. Plain output includes the organization, contributor, count, and repository details. --json emits the same information as a structured report. This command reads GitHub data without changing remote state."
		labels:   ["commands", "discovery", "spec"]
	},
	{
		name:     "label.matrix"
		title:    "Existing Label Behaviour"
		filepath: "examples/design.label-matrix.csv"
		arguments: ["format-csv=table"]
		labels:   ["csv", "labels", "existing-gh"]
	},
	{
		name:     "release.matrix"
		title:    "Existing Release Behaviour"
		filepath: "examples/design.release-matrix.csv"
		arguments: ["format-csv=table"]
		labels:   ["csv", "releases", "existing-gh"]
	},
	{
		name:     "search.query"
		title:    "Existing Search Shapes"
		filepath: "examples/search-query.ts"
		labels:   ["typescript", "search", "existing-gh"]
	},
	{
		name:     "gh.repo.edit.flags"
		title:    "Existing gh Repo Edit Flags"
		filepath: "examples/design.gh-repo-edit.csv"
		arguments: ["format-csv=table"]
		labels:   ["csv", "github", "existing-gh"]
	},
	{
		name:     "repo.discovery"
		title:    "Existing Discovery Shape"
		filepath: "examples/repo-discovery.ts"
		labels:   ["typescript", "discovery", "existing-gh"]
	},
	{
		name:     "project.open-questions"
		title:    "Current Limitations"
		markdown: "Repository sync is push-only. Unattended updates require the same explicit deletion and visibility flags as interactive use. Python dynamic versions and native wheel target matrices, package-registry publication, and custom Rust target triples are unsupported. Release notes support generate-notes, notes-from-tag, and notes-file; no template engine is configured."
		labels:   ["questions", "sync", "policy"]
	},
]

relationships: [
	{
		from:   "repo.config.example"
		to:     "repo.config.fields"
		label:  "described_by"
		labels: ["configuration", "documentation"]
	},
	{
		from:   "repo.config.example"
		to:     "sync.types"
		label:  "shaped_by"
		labels: ["sync", "types"]
	},
	{
		from:   "command.matrix"
		to:     "command.flows"
		label:  "illustrated_by"
		labels: ["commands", "workflow"]
	},
	{
		from:   "command.matrix"
		to:     "gh.repo.edit.flags"
		label:  "backs_onto"
		labels: ["commands", "github"]
	},
	{
		from:   "command.matrix"
		to:     "label.matrix"
		label:  "extends_to"
		labels: ["commands", "labels"]
	},
	{
		from:   "command.matrix"
		to:     "release.matrix"
		label:  "extends_to"
		labels: ["commands", "releases"]
	},
	{
		from:   "command.matrix"
		to:     "search.query"
		label:  "extends_to"
		labels: ["commands", "search"]
	},
	{
		from:   "repo.discovery"
		to:     "command.matrix"
		label:  "supports"
		labels: ["discovery", "commands"]
	},
]

argumentRegistry: {
	version: "1"
	arguments: [
		{
			name:          "format-csv"
			valueType:     "enum"
			scopes: ["note"]
			allowedValues: ["table"]
			defaultValue:  "table"
		},
	]
}
