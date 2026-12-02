package config

import (
	"fmt"
	"regexp"
	"strings"
	"text/scanner"
)

var semverPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

func IsSemver(version string) bool {
	return semverPattern.MatchString(version)
}

func parseReleaseVersion(raw string, release *ReleaseConfigRaw) error {
	var s scanner.Scanner
	s.Init(strings.NewReader(raw))
	s.Mode = scanner.ScanIdents | scanner.ScanStrings | scanner.ScanComments | scanner.SkipComments
	s.Whitespace &^= 1 << '\n'
	var scanErr error
	s.Error = func(_ *scanner.Scanner, message string) {
		scanErr = fmt.Errorf("invalid release: %s", message)
	}
	fields := map[string]*string{"version": &release.Version, "versionSource": &release.VersionSource}
	for token := s.Scan(); token != scanner.EOF; token = s.Scan() {
		field := s.TokenText()
		value := fields[field]
		if token != scanner.Ident || value == nil {
			continue
		}
		s.Whitespace |= 1 << '\n'
		isString := s.Scan() == ':' && s.Scan() == scanner.String
		s.Whitespace &^= 1 << '\n'
		if !isString {
			return fmt.Errorf("release.%s must be a non-empty string literal", field)
		}
		literal := s.TokenText()
		separator := s.Scan()
		if len(literal) < 2 || strings.TrimSpace(literal[1:len(literal)-1]) == "" ||
			(separator != '\n' && separator != ',' && separator != scanner.EOF) {
			return fmt.Errorf("release.%s must be a non-empty string literal", field)
		}
		if *value != "" {
			return fmt.Errorf("duplicate release.%s", field)
		}
		*value = literal[1 : len(literal)-1]
	}
	return scanErr
}
