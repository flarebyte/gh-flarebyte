package config

import "testing"

func TestParseComplex(t *testing.T) {
	for _, input := range []string{"", "complex: {}", "// complex: { minCodeLines: 17 }", "custom: { complex: { minCodeLines: 17 } }"} {
		cfg, err := parseComplex(input)
		if err != nil || cfg.MinCodeLines != 100 || len(cfg.MaxFiles) != 0 {
			t.Fatalf("%q: got %+v, %v", input, cfg, err)
		}
	}
	cfg, err := parseComplex("complex: {\n// } comment\nminCodeLines: 0, maxFiles: { go: 3, python: 2 }\n}")
	if err != nil || cfg.MinCodeLines != 0 || cfg.MaxFiles["go"] != 3 || cfg.MaxFiles["python"] != 2 {
		t.Fatalf("got %+v, %v", cfg, err)
	}
}

func TestParseComplexRejectsInvalidSettings(t *testing.T) {
	for _, input := range []string{
		"complex: 1", "complex: {", "complex: {}\ncomplex: {}", "complex: {} & {}",
		`"complex": {}`, "complex?: {}", "complex!: {}",
		"complex: { unknown: 1 }", "complex: { minCodeLines: -1 }", "complex: { minCodeLines: 1.5 }",
		"complex: { minCodeLines: 1 + 2 }", "complex: { minCodeLines: 9999999999999999999999999 }",
		"complex: { minCodeLines: 1, minCodeLines: 2 }", "complex: { maxFiles: 2 }",
		"complex: { maxFiles: { other: 4 } }", "complex: { maxFiles: { go: 0 } }",
		"complex: { maxFiles: { go: 1, go: 2 } }", "complex: { maxFiles: { go: \"2\" } }",
	} {
		if _, err := parseComplex(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}
