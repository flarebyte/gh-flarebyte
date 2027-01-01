// purpose: Rank repository files by the complexity scores reported by scc.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/flarebyte/gh-flarebyte/internal/config"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"
)

type complexFile struct {
	Path       string `json:"path" yaml:"path"`
	CodeLines  int    `json:"codeLines" yaml:"codeLines"`
	Complexity int    `json:"complexity" yaml:"complexity"`
}

type complexLanguage struct {
	Language string        `json:"language" yaml:"language"`
	Files    []complexFile `json:"files" yaml:"files"`
}

type complexReport struct {
	Languages []complexLanguage `json:"languages" yaml:"languages"`
}

var complexExtensions = map[string][]string{
	"go": {"go"}, "dart": {"dart"}, "python": {"py"}, "rust": {"rs"},
	"swift": {"swift"}, "typescript": {"ts", "tsx", "mts", "cts", "d.ts"},
	"kotlin": {"kt", "kts"},
}

func newComplexCobraCommand(stdout, stderr io.Writer) *cobra.Command {
	var format string
	cmd := &cobra.Command{
		Use: "complex", Short: "Show the most complex files per language using scc", Args: noExtraArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			switch format {
			case "markdown", "json", "yaml":
				return resultToError(runComplex(format, stdout, stderr))
			default:
				err := errors.New("invalid invocation: expected --format markdown|json|yaml")
				fmt.Fprintln(stderr, err)
				return exitCodeError{code: ExitUsage, err: err}
			}
		},
	}
	cmd.Flags().StringVar(&format, "format", "markdown", "Output format: markdown, json, or yaml")
	return cmd
}

func runComplex(format string, stdout, stderr io.Writer) Result {
	cfg, usage := loadConfigOrUsage(stderr)
	if usage != nil {
		return *usage
	}
	err := writeComplexReport(cfg, format, stdout)
	if err != nil {
		fmt.Fprintf(stderr, "complex: %v\n", err)
		return Result{ExitCode: ExitFailure, Err: err}
	}
	return Result{ExitCode: ExitOK}
}

func writeComplexReport(cfg config.Config, format string, stdout io.Writer) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	raw, err := scanComplex(cfg.Build.Language)
	if err != nil {
		return err
	}
	report, err := collectComplex(raw, root, cfg)
	if err != nil {
		return err
	}
	data, err := renderComplex(report, format)
	if err != nil {
		return err
	}
	_, err = stdout.Write(data)
	return err
}

func scanComplex(main string) (string, error) {
	env := os.Environ()
	_, diagnostic, err := runCommandCapture("scc", []string{"--no-config", "--help"}, env)
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New(complexInstallMessage(runtime.GOOS))
	}
	args := []string{"--by-file", "--format", "json"}
	switch {
	case err == nil:
		args = append(args, "--no-config")
	case !strings.Contains(diagnostic, "unknown flag: --no-config"):
		return "", fmt.Errorf("scc compatibility check failed: %w (%s)", err, ccDiagnostic(diagnostic))
	}

	var extensions []string
	for _, language := range complexLanguageOrder(main) {
		extensions = append(extensions, complexExtensions[language]...)
	}
	args = append(args, "--include-ext", strings.Join(extensions, ","), "--count-as", "mts:TypeScript,cts:TypeScript", ".")
	report, diagnostic, err := runCommandCapture("scc", args, env)
	if err != nil {
		return "", fmt.Errorf("scc scan failed: %w (%s)", err, ccDiagnostic(diagnostic))
	}
	return report, nil
}

func complexInstallMessage(goos string) string {
	message := "scc was not found on PATH"
	if goos == "darwin" {
		message += "\nInstall with Homebrew: brew install scc\nDocumentation: https://github.com/boyter/scc"
	}
	return message
}

func complexLanguageOrder(main string) []string {
	order := []string{main}
	for _, side := range []string{"python", "typescript"} {
		if side != main {
			order = append(order, side)
		}
	}
	return order
}

type sccComplexFile struct {
	Location   string
	Code       *int
	Complexity *int
}

func collectComplex(raw, root string, cfg config.Config) (complexReport, error) {
	report := complexReport{Languages: []complexLanguage{}}
	var buckets []struct {
		Files *[]sccComplexFile
	}
	if err := json.Unmarshal([]byte(raw), &buckets); err != nil {
		return report, fmt.Errorf("invalid scc report: %w", err)
	}
	if buckets == nil {
		return report, errors.New("invalid scc report: expected an array")
	}

	order := complexLanguageOrder(cfg.Build.Language)
	languages := map[string]string{}
	for _, language := range order {
		for _, extension := range complexExtensions[language] {
			languages["."+extension] = language
		}
	}
	byLanguage := map[string][]complexFile{}
	seen := map[string]bool{}
	script := complexToolingRoot(cfg.Script, "script")
	e2e := complexToolingRoot(cfg.E2E, "e2e")
	for _, bucket := range buckets {
		if bucket.Files == nil {
			return report, errors.New("invalid scc report: missing Files array")
		}
		for _, file := range *bucket.Files {
			path, err := complexRelativePath(root, file.Location)
			if err != nil || file.Code == nil || file.Complexity == nil || *file.Code < 0 || *file.Complexity < 0 {
				return report, fmt.Errorf("invalid scc file record for %q", file.Location)
			}
			language := languages[strings.ToLower(filepath.Ext(path))]
			if language == "" || (language != cfg.Build.Language && !complexWithin(script, path) && !complexWithin(e2e, path)) {
				continue
			}
			if seen[path] || *file.Code < cfg.Complex.MinCodeLines {
				continue
			}
			seen[path] = true
			byLanguage[language] = append(byLanguage[language], complexFile{filepath.ToSlash(path), *file.Code, *file.Complexity})
		}
	}

	for _, language := range order {
		files := byLanguage[language]
		if len(files) == 0 {
			continue
		}
		sort.Slice(files, func(i, j int) bool {
			if files[i].Complexity != files[j].Complexity {
				return files[i].Complexity > files[j].Complexity
			}
			return files[i].Path < files[j].Path
		})
		cap := cfg.Complex.MaxFiles[language]
		if cap == 0 {
			cap = config.DefaultComplexMaxFiles
		}
		report.Languages = append(report.Languages, complexLanguage{language, files[:min(cap, len(files))]})
	}
	return report, nil
}

func complexToolingRoot(tooling *config.ToolingConfig, fallback string) string {
	if tooling != nil {
		return filepath.FromSlash(tooling.Root)
	}
	return fallback
}

func complexRelativePath(root, path string) (string, error) {
	if path == "" || strings.ContainsRune(path, 0) {
		return "", errors.New("missing or invalid file path")
	}
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) {
		if filepath.VolumeName(path) != "" {
			return "", errors.New("volume-relative file path")
		}
		path = filepath.Join(root, path)
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return "", err
	}
	if relative == "." || !complexWithin(".", relative) {
		return "", errors.New("file path outside the scan root")
	}
	return relative, nil
}

func complexWithin(dir, path string) bool {
	relative, err := filepath.Rel(dir, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func renderComplex(report complexReport, format string) ([]byte, error) {
	switch format {
	case "json":
		data, err := json.MarshalIndent(report, "", "  ")
		return append(data, '\n'), err
	case "yaml":
		return yaml.Marshal(report)
	}

	var out strings.Builder
	if len(report.Languages) == 0 {
		out.WriteString("No files meet the complexity report criteria.\n")
	}
	for _, group := range report.Languages {
		fmt.Fprintf(&out, "## %s\n\n| Complexity | Code lines | Path |\n| ---: | ---: | --- |\n", group.Language)
		for _, file := range group.Files {
			fmt.Fprintf(&out, "| %d | %d | %s |\n", file.Complexity, file.CodeLines, markdownDiffPath(file.Path))
		}
		out.WriteByte('\n')
	}
	return []byte(out.String()), nil
}
