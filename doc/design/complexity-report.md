# Proposed `gh flarebyte complex` command

Run `gh flarebyte complex` from the repository root to find files worth
reviewing for complexity. The report ranks files within each language using
the raw complexity score estimated by `scc`. It runs locally without GitHub
authentication. The command's help is available without project configuration
or `scc`.

## Configuration

Add an optional `complex` block to `.gh-flarebyte.cue`:

```cue
complex: {
	maxFiles: {
		go:         15
		python:     5
		typescript: 8
	}
	minCodeLines: 100
}
```

- `maxFiles` sets a positive integer cap per language. Each omitted cap defaults
  to 10. The keys use the same names as `build.language`: `go`, `dart`, `python`,
  `rust`, `swift`, `typescript`, and `kotlin`. A cap does not enable a language.
- `minCodeLines` defaults to 100 and applies to every language. A file qualifies
  at the threshold. Set the value to 0 to disable the filter. Use `scc`'s
  `Code` count, which excludes comments and blank lines.
- Accept literal integer values and allow either setting to be omitted. Report
  unknown or duplicate fields, unknown language keys, invalid types and
  out-of-range values through the existing configuration error path.

## File scope and ranking

- Scan the configured main language throughout the working tree, including its
  tests. Include Python and TypeScript files under the configured `script.root`
  and `e2e.root` paths. When a tooling block is absent, use the conventional
  `script/` or `e2e/` directory if present. Either root can contain both side
  languages, independent of the configured runtime. Combine overlapping roots
  and report a language only once if it also serves as the main language.
- Select source extensions for the supported languages. Group `.ts`, `.tsx`,
  `.mts`, and `.cts` as TypeScript. Honor normal `scc` ignore files, including
  `.gitignore` and, where supported by the installed version, `.sccignore`. Keep
  the scoring and output flags under the
  command's control.
- Apply the line filter first. Within each language, sort by descending
  complexity and break ties by ascending repository-relative path. Show up to
  the configured number of file rows, with the path, code lines and complexity
  score. Show the main language first, followed by any qualifying side
  languages in Python, TypeScript order.
- A completed scan exits 0, even when no files qualify.
  Configuration errors follow the existing CLI exit
  convention. Missing tooling, failed scans and invalid tool output exit 1
  with a diagnostic on stderr.

## Output formats

Use `gh flarebyte complex [--format markdown|json|yaml]`, matching the flag,
accepted values and default of `gh flarebyte diff`. All formats render the same
ranked results.

- `markdown` is the default. Show a heading and a table for each language.
  Include complexity, code lines and the full repository-relative path.
  Escape paths for Markdown and print a clear message when no files qualify.
- `json` and `yaml` write a single structured report to stdout. The report has
  a `languages` array. Each entry has a canonical `language` and a `files`
  array with a `path` string and integer `codeLines` and `complexity` fields.
  Preserve Markdown report order. An empty report has an empty `languages` array.
- Use forward slashes in reported paths across platforms. Send diagnostics to
  stderr in all formats. Reject unknown formats through the existing usage
  error path before starting a scan.

## Tooling

Support macOS and Linux, with Windows compatibility as a target. Resolve and
run `scc` from PATH using Go's executable lookup and argument passing. On
Windows this must work with `scc.exe`. Use native path operations for scanning
and scope checks. If `scc` is missing, say it was not found on PATH. On macOS,
also print `brew install scc` and link to the upstream documentation. Use a single
`scc --by-file --format json` scan with the relevant extensions. Read each
file's `Location`, `Code` and `Complexity` in Go. Filtering, grouping, sorting
and limiting the rows are part of the Go command. The `scc` size exclusion
option skips large files and cannot express a minimum code-line count.
[Upstream scc documentation](https://github.com/boyter/scc)
[Homebrew formula](https://formulae.brew.sh/formula/scc)
