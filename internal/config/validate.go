// purpose: Enforce semantic and structural validity rules for loaded gh-flarebyte configuration.
// responsibilities: Validate required fields/enums; enforce cross-field constraints; return user-actionable error messages.
// architecture notes: Validation is intentionally centralized so every command using config.Load shares identical rule enforcement and failure wording.
package config

import (
	"errors"
	"fmt"
)

func Validate(cfg Config) error {
	if err := validateTooling("e2e", cfg.E2E); err != nil {
		return err
	}
	if err := validateTooling("script", cfg.Script); err != nil {
		return err
	}
	if err := validateSharedToolingDependencies(cfg); err != nil {
		return err
	}

	if cfg.Project.Org == "" {
		return errors.New("invalid project.org: value is required")
	}
	if cfg.Project.Repo == "" {
		return errors.New("invalid project.repo: value is required")
	}
	if cfg.Repository.DefaultBranch == "" {
		return errors.New("invalid repository.defaultBranch: value is required")
	}
	switch cfg.Repository.Visibility {
	case "public", "private", "internal":
	default:
		return fmt.Errorf("invalid repository.visibility %q: expected public, private, or internal", cfg.Repository.Visibility)
	}
	if len(cfg.Repository.Topics) == 0 {
		return errors.New("invalid repository.topics: at least one topic is required")
	}
	if len(cfg.Repository.Labels) == 0 {
		return errors.New("invalid repository.labels: at least one label is required")
	}
	for _, label := range cfg.Repository.Labels {
		if label.Name == "" {
			return errors.New("invalid repository.labels.name: value is required")
		}
		if label.Color == "" {
			return fmt.Errorf("invalid repository.labels[%s].color: value is required", label.Name)
		}
	}
	if cfg.Sync.Mode != "push" {
		return fmt.Errorf("invalid sync.mode %q: expected push", cfg.Sync.Mode)
	}
	switch cfg.DevOutput.Color {
	case "auto", "true", "false":
	default:
		return fmt.Errorf("invalid devOutput.color %q: expected true, false, or auto", cfg.DevOutput.Color)
	}
	switch cfg.DevOutput.Style {
	case "summary", "per_test":
	default:
		return fmt.Errorf("invalid devOutput.style %q: expected summary or per_test", cfg.DevOutput.Style)
	}
	if cfg.Coverage.DefaultMinPercent != nil {
		if *cfg.Coverage.DefaultMinPercent < 0 || *cfg.Coverage.DefaultMinPercent > 100 {
			return fmt.Errorf("invalid coverage.min %.2f: expected between 0 and 100", *cfg.Coverage.DefaultMinPercent)
		}
	}
	switch cfg.Build.Language {
	case "go", "dart", "python", "rust", "swift", "typescript", "kotlin":
	default:
		return fmt.Errorf("invalid build.language %q: expected go, dart, python, rust, swift, typescript, or kotlin", cfg.Build.Language)
	}
	if cfg.Go.CGO.CC != "" && !cfg.Go.CGO.Enabled {
		return errors.New("invalid go.cgo.cc: requires go.cgo.enabled=true")
	}
	if cfg.Go.CGO.CXX != "" && !cfg.Go.CGO.Enabled {
		return errors.New("invalid go.cgo.cxx: requires go.cgo.enabled=true")
	}
	if cfg.Build.Language == "python" && cfg.Build.Mode != "package" {
		return errors.New(`invalid build.mode: Python supports "package" mode only`)
	}
	if cfg.Build.Language == "kotlin" {
		if cfg.Build.Mode != "library" && cfg.Build.Mode != "binary" {
			return errors.New(`invalid build.mode: Kotlin supports "library" or "binary" JVM builds`)
		}
		if cfg.Build.MainPackage != "" || len(cfg.Build.Targets) != 0 {
			return errors.New("invalid build: Kotlin uses the root Gradle application configuration and does not support mainPackage or targets")
		}
		if len(cfg.Build.Packages) != 1 || cfg.Build.Packages[0] != "./..." {
			return errors.New(`invalid build.packages: Kotlin initially supports ["./..."] for one root Gradle project`)
		}
	}
	if cfg.Build.Language == "typescript" {
		if cfg.Build.Mode != "library" && cfg.Build.Mode != "binary" {
			return errors.New(`invalid build.mode: TypeScript supports "library" verification or "binary" CLI builds`)
		}
		if len(cfg.Build.Packages) != 1 || cfg.Build.Packages[0] != "./..." {
			return errors.New(`invalid build.packages: TypeScript initially supports ["./..."] for one root tsconfig.json project`)
		}
		if cfg.Build.Mode == "binary" && cfg.Build.MainPackage == "" {
			return errors.New(`invalid build.mainPackage: TypeScript CLI builds require a source entry point such as "src/cli.ts"`)
		}
		if cfg.Build.Mode == "library" && (cfg.Build.MainPackage != "" || len(cfg.Build.Targets) != 0) {
			return errors.New(`invalid build: TypeScript library verification does not use mainPackage or targets`)
		}
	}
	switch cfg.Build.Mode {
	case "package":
		if cfg.Build.Language != "python" && cfg.Build.Language != "rust" {
			return errors.New(`invalid build.mode: "package" requires build.language: "python" or "rust"`)
		}
		if cfg.Build.OutputDir == "" || cfg.Build.ChecksumFile == "" {
			return errors.New("invalid build: package mode requires outputDir and checksumFile")
		}
		if len(cfg.Build.Targets) != 0 {
			return errors.New("invalid build.targets: package builds do not support a target matrix")
		}
	case "binary":
		if cfg.Build.OutputDir == "" {
			return errors.New("invalid build.outputDir: value is required")
		}
		if cfg.Build.ChecksumFile == "" {
			return errors.New("invalid build.checksumFile: value is required")
		}
		if len(cfg.Build.Targets) == 0 && cfg.Build.Language != "kotlin" {
			return errors.New("invalid build.targets: at least one target is required")
		}
		for _, target := range cfg.Build.Targets {
			if !targetPattern.MatchString(target) {
				return fmt.Errorf("invalid build.targets entry %q: expected os-arch format such as linux-amd64 or windows-amd64", target)
			}
		}
	case "library":
		if len(cfg.Build.Packages) == 0 {
			return errors.New("invalid build.packages: at least one package pattern is required in library mode")
		}
	default:
		return fmt.Errorf("invalid build.mode %q: expected binary, library, or package", cfg.Build.Mode)
	}
	switch cfg.Release.NotesMode {
	case "generate-notes", "notes-from-tag":
	case "notes-file":
		if cfg.Release.ReleaseNotesFilePath == "" {
			return errors.New("invalid release.releaseNotesFilePath: value is required when release.notesMode is notes-file")
		}
	default:
		return fmt.Errorf("invalid release.notesMode %q: expected generate-notes, notes-from-tag, or notes-file", cfg.Release.NotesMode)
	}
	if (cfg.Release.Version == "") == (cfg.Release.VersionSource == "") {
		return errors.New("set exactly one of release.version or release.versionSource")
	}
	if cfg.Release.Version != "" && !IsSemver(cfg.Release.Version) {
		return fmt.Errorf("invalid release.version %q: semantic version required", cfg.Release.Version)
	}
	if cfg.Release.TagPrefix == "" {
		return errors.New("invalid release.tagPrefix: value is required")
	}
	if cfg.Release.IncludeArtifacts {
		if cfg.Release.ArtifactDir == "" {
			return errors.New("invalid release.artifactDir: value is required when release.includeArtifacts is true")
		}
		if cfg.Build.Mode == "library" {
			return errors.New(`invalid config: build.mode is "library" and release.includeArtifacts is true. Use build.mode: "library" with release.includeArtifacts: false`)
		}
	}
	return nil
}
