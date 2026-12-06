// purpose: Validate Flyb manifests and regenerate design Markdown.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/flarebyte/gh-flarebyte/internal/config"
	"github.com/spf13/cobra"
)

func newDocCobraCommand(stdout, stderr io.Writer) *cobra.Command {
	return &cobra.Command{
		Use: "doc", Short: "Validate Flyb manifests and generate design Markdown", Args: noExtraArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return resultToError(runDoc(ctx, stdout, stderr))
		},
	}
}

func runDoc(ctx context.Context, stdout, stderr io.Writer) (result Result) {
	start := time.Now()
	cfg := config.Config{
		Doc:       config.DocConfig{InputDir: config.DefaultDocInputDir},
		DevOutput: config.DevOutputConfig{Color: "auto", ShowPassed: true},
	}
	defer func() { printDevResult(stdout, stderr, cfg, "doc", start, result) }()
	if err := generateDesignDocs(ctx, stdout, stderr, &cfg); err != nil {
		fmt.Fprintln(stderr, err)
		return Result{ExitCode: ExitFailure, Err: err}
	}
	return Result{ExitCode: ExitOK}
}

func generateDesignDocs(ctx context.Context, stdout, stderr io.Writer, cfg *config.Config) error {
	configPath, err := config.ResolvePath("")
	if err != nil {
		return err
	}
	loaded, err := config.Load(configPath)
	switch {
	case err == nil:
		*cfg = loaded
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	flyb, err := exec.LookPath("flyb")
	if err != nil {
		return fmt.Errorf("flyb is unavailable on PATH: %w\nOn macOS, install it with brew install flarebyte/tap/baldrick-flying-buttress\nhttps://github.com/flarebyte/baldrick-flying-buttress#readme", err)
	}
	inputDir := cfg.Doc.InputDir
	if !filepath.IsAbs(inputDir) {
		inputDir = filepath.Join(filepath.Dir(configPath), inputDir)
	}
	manifests, err := docManifests(inputDir)
	if err != nil {
		return err
	}
	for _, phase := range [][]string{{"validate"}, {"generate", "markdown"}} {
		for _, manifest := range manifests {
			args := append(append([]string{}, phase...), "--config", manifest)
			cmd := exec.CommandContext(ctx, flyb, args...)
			cmd.Stdout = stdout
			cmd.Stderr = stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("flyb %s failed for %q: %w", phase[0], manifest, err)
			}
		}
	}
	return nil
}

func docManifests(inputDir string) ([]string, error) {
	var manifests []string
	err := filepath.WalkDir(inputDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == inputDir && !entry.IsDir() {
			return fmt.Errorf("%q is not a directory", inputDir)
		}
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".flyb.cue") {
			manifests = append(manifests, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("search Flyb input directory: %w", err)
	}
	if len(manifests) == 0 {
		return nil, fmt.Errorf("no Flyb manifests under %q; add a *.flyb.cue file", inputDir)
	}
	return manifests, nil
}
