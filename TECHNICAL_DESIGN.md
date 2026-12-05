# gh-flarebyte technical design

The Go entry point in [cmd/gh-flarebyte](cmd/gh-flarebyte) invokes the commands
in [internal/cli](internal/cli). [internal/config](internal/config) loads and
validates the CUE project configuration. The CLI uses that configuration to
select external toolchains for builds, tests, and releases.

The [design reference](doc/design/gh-flarebyte.md) documents the configuration
and command contracts. [Contributing](CONTRIBUTING.md) covers the build and
verification commands. The [end-to-end suites](e2e) include shared Python
repository organisation checks and Bun tests that exercise the built CLI.
