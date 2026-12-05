// purpose: Resolve the optional Flyb manifest directory.
package config

import (
	"fmt"
	"strings"
)

func parseDoc(raw string) (DocConfig, error) {
	cfg := DocConfig{InputDir: DefaultDocInputDir}
	values, err := parseStringObject(raw, "doc")
	if err != nil {
		return cfg, err
	}
	for _, name := range toolingKeys(values) {
		if name != "inputDir" {
			return cfg, fmt.Errorf("unknown field %q in doc", name)
		}
		dir, ok := values[name].(string)
		if !ok || strings.TrimSpace(dir) == "" {
			return cfg, fmt.Errorf("doc.inputDir must be a non-empty string")
		}
		cfg.InputDir = dir
	}
	return cfg, nil
}
