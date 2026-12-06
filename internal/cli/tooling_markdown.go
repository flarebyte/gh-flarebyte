// purpose: Format Markdown files directly under the repository root with Biome.
package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const localBiomePath = "node_modules/.bin/biome"

func formatRootMarkdown(env []string) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("find root Markdown files: %w", err)
	}
	var paths []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && filepath.Ext(entry.Name()) == ".md" {
			paths = append(paths, filepath.Join(root, entry.Name()))
		}
	}
	if len(paths) == 0 {
		return nil
	}
	biome, err := findStyleTool("biome", []string{root}, localBiomePath)
	if err != nil {
		return fmt.Errorf("root Markdown formatting requires Biome. On macOS, run brew install biome\nhttps://biomejs.dev/installation/install-biome/")
	}
	cmd := exec.Command(biome, append([]string{"format", "--write"}, paths...)...)
	cmd.Dir, cmd.Env = root, env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("format root Markdown with Biome: %w", commandError(err, string(out)))
	}
	return nil
}
