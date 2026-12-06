// purpose: Validate Seer and Flyb manifests and regenerate documentation.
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
		Use: "doc", Short: "Validate Seer and Flyb manifests and generate documentation", Args: noExtraArgs,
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
	if err := generateDocs(ctx, stdout, stderr, &cfg); err != nil {
		fmt.Fprintln(stderr, err)
		return Result{ExitCode: ExitFailure, Err: err}
	}
	return Result{ExitCode: ExitOK}
}

func generateDocs(ctx context.Context, stdout, stderr io.Writer, cfg *config.Config) error {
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

	inputDir := cfg.Doc.InputDir
	if !filepath.IsAbs(inputDir) {
		inputDir = filepath.Join(filepath.Dir(configPath), inputDir)
	}
	manifests, err := docManifests(inputDir)
	if err != nil {
		return err
	}
	for _, tool := range []struct {
		name, project string
		generate      []string
	}{
		{name: "seer", project: "baldrick-seer", generate: []string{"report", "generate"}},
		{name: "flyb", project: "baldrick-flying-buttress", generate: []string{"generate", "markdown"}},
	} {
		files := manifests[tool.name]
		if len(files) == 0 {
			continue
		}
		binary, err := exec.LookPath(tool.name)
		if err != nil {
			return fmt.Errorf("%s is unavailable on PATH: %w\nOn macOS, install it with brew install flarebyte/tap/%s\nhttps://github.com/flarebyte/%s#readme", tool.name, err, tool.project, tool.project)
		}
		if err := runDocPhases(ctx, stdout, stderr, tool.name, binary, files, tool.generate); err != nil {
			return err
		}
	}
	return nil
}

func runDocPhases(ctx context.Context, stdout, stderr io.Writer, tool, binary string, manifests, generate []string) error {
	for _, phase := range [][]string{{"validate"}, generate} {
		for _, manifest := range manifests {
			args := append(append([]string{}, phase...), "--config", manifest)
			cmd := exec.CommandContext(ctx, binary, args...)
			cmd.Stdout = stdout
			cmd.Stderr = stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("%s %s failed for %q: %w", tool, strings.Join(phase, " "), manifest, err)
			}
		}
	}
	return nil
}

func docManifests(inputDir string) (map[string][]string, error) {
	manifests := make(map[string][]string)
	err := filepath.WalkDir(inputDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == inputDir && !entry.IsDir() {
			return fmt.Errorf("%q is not a directory", inputDir)
		}
		if entry.Type().IsRegular() {
			switch name := entry.Name(); {
			case strings.HasSuffix(name, ".seer.cue"):
				manifests["seer"] = append(manifests["seer"], path)
			case strings.HasSuffix(name, ".flyb.cue"):
				manifests["flyb"] = append(manifests["flyb"], path)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("search documentation input directory: %w", err)
	}
	if len(manifests) == 0 {
		return nil, fmt.Errorf("no Seer or Flyb manifests under %q. Add a *.seer.cue or *.flyb.cue file", inputDir)
	}
	return manifests, nil
}
