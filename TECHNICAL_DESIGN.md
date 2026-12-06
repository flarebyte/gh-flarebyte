# gh-flarebyte technical design

The Go entry point in [cmd/gh-flarebyte](cmd/gh-flarebyte) invokes the commands
in [internal/cli](internal/cli). [internal/config](internal/config) loads and
validates the CUE project configuration. The CLI uses that configuration to
select external toolchains for builds, tests, and releases.

The [design reference](doc/design/gh-flarebyte.md) documents the configuration
and command contracts. [Contributing](CONTRIBUTING.md) covers the build and
verification commands. The [end-to-end suites](e2e) use Python unittest for
repository organisation checks and tests that exercise the built CLI.

## File-level metadata

Thoth records describe Go source files, Go tests, and Python tests selected by
the metadata pipelines. Each record's `locator` gives its source path.
`purpose` explains why the file exists, `responsibilities` describes what it
owns, and `architecture_notes` captures design constraints or conventions.
Start with the record for the file you're investigating, then follow its
source path. [Browse Thoth metadata](thoth-meta) · [Example record](thoth-meta/go/internal/cli/doc.go.thoth.yaml)

Use `gh flarebyte meta` to refresh generated fields such as imports and
function lists. Review the curated fields when a file's role changes.
