// purpose: Parse the optional file complexity report settings.
package config

import (
	"fmt"
	"strconv"
	"strings"
	"text/scanner"
)

func parseComplex(raw string) (ComplexConfig, error) {
	cfg := ComplexConfig{MinCodeLines: 100}
	var s scanner.Scanner
	s.Init(strings.NewReader(raw))
	s.Mode = scanner.ScanIdents | scanner.ScanInts | scanner.ScanStrings | scanner.ScanComments | scanner.SkipComments
	// Only the complex block is parsed here. The rest of the config has its own loader.
	s.Error = func(*scanner.Scanner, string) {}
	depth, found := 0, false
	for tok := s.Scan(); tok != scanner.EOF; {
		switch {
		case tok == '{' || tok == '[' || tok == '(':
			depth++
		case tok == '}' || tok == ']' || tok == ')':
			depth--
		case depth == 0 && isComplexLabel(tok, s.TokenText()):
			quoted := tok == scanner.String
			tok = s.Scan()
			if tok == '?' || tok == '!' || (quoted && tok == ':') {
				return cfg, fmt.Errorf("complex must use an unquoted field without a constraint marker")
			}
			if tok != ':' {
				continue
			}
			if found {
				return cfg, fmt.Errorf("duplicate complex block")
			}
			found = true
			if s.Scan() != '{' {
				return cfg, fmt.Errorf("complex requires an object")
			}
			if err := parseComplexFields(&s, &cfg); err != nil {
				return cfg, err
			}
			tok = s.Scan()
			if tok != scanner.EOF && tok != scanner.Ident && tok != ',' {
				return cfg, fmt.Errorf("complex requires a literal object")
			}
			continue
		}
		tok = s.Scan()
	}
	return cfg, nil
}

func isComplexLabel(token rune, label string) bool {
	if token == scanner.String {
		value, err := strconv.Unquote(label)
		return err == nil && value == "complex"
	}
	return token == scanner.Ident && label == "complex"
}

func parseComplexFields(s *scanner.Scanner, cfg *ComplexConfig) error {
	seen := map[string]bool{}
	for tok := s.Scan(); tok != '}'; tok = s.Scan() {
		if tok == ',' {
			continue
		}
		field := s.TokenText()
		if tok != scanner.Ident || (field != "maxFiles" && field != "minCodeLines") {
			return fmt.Errorf("invalid complex field %q", field)
		}
		if seen[field] || s.Scan() != ':' {
			return fmt.Errorf("invalid or duplicate complex.%s", field)
		}
		seen[field] = true
		if field == "minCodeLines" {
			n, err := complexInt(s, "complex.minCodeLines", 0)
			if err != nil {
				return err
			}
			cfg.MinCodeLines = n
			continue
		}
		caps, err := parseComplexCaps(s)
		if err != nil {
			return err
		}
		cfg.MaxFiles = caps
	}
	return nil
}

func parseComplexCaps(s *scanner.Scanner) (map[string]int, error) {
	if s.Scan() != '{' {
		return nil, fmt.Errorf("complex.maxFiles requires an object")
	}
	caps := map[string]int{}
	for tok := s.Scan(); tok != '}'; tok = s.Scan() {
		if tok == ',' {
			continue
		}
		language := s.TokenText()
		switch language {
		case "go", "dart", "python", "rust", "swift", "typescript", "kotlin":
		default:
			return nil, fmt.Errorf("invalid complex.maxFiles language %q", language)
		}
		if caps[language] != 0 || s.Scan() != ':' {
			return nil, fmt.Errorf("invalid or duplicate complex.maxFiles.%s", language)
		}
		n, err := complexInt(s, "complex.maxFiles."+language, 1)
		if err != nil {
			return nil, err
		}
		caps[language] = n
	}
	return caps, nil
}

func complexInt(s *scanner.Scanner, field string, minimum int) (int, error) {
	tok := s.Scan()
	n, err := strconv.Atoi(s.TokenText())
	if tok != scanner.Int || err != nil || n < minimum {
		return 0, fmt.Errorf("%s must be an integer of at least %d", field, minimum)
	}
	return n, nil
}
