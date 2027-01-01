rules: [{
	name:               "cli"
	description:        "Cobra command wiring, command workflows, and terminal output."
	purpose:            "Translate shell invocations into repository operations and developer workflows."
	architecture_notes: "Command handlers load typed project settings from internal/config and delegate to shared tooling and language adapters."
	responsibilities: [
		"Define commands, flags, and exit statuses.",
		"Orchestrate repository changes, releases, and external toolchains.",
		"Report command results and diagnostics.",
	]
	filters: {
		include: {
			extensions: [".go"]
			pathPrefixes: ["internal/cli/"]
		}
		exclude: {
			names: ["*_test.go"]
			directories: ["testdata"]
		}
	}
	scripts: [{
		name:    "package-files"
		path:    "script/check_canopy_package_files.py"
		version: 1
	}]
}, {
	name:               "config"
	description:        "Typed settings and validation for .gh-flarebyte.cue."
	purpose:            "Give command handlers a validated project configuration."
	architecture_notes: "The loader parses the supported literal CUE dialect into Go types and applies validation before the CLI consumes it."
	responsibilities: [
		"Resolve and load the project configuration file.",
		"Parse supported fields and apply defaults.",
		"Validate settings and report actionable errors.",
	]
	filters: {
		include: {
			extensions: [".go"]
			pathPrefixes: ["internal/config/"]
		}
		exclude: {
			names: ["*_test.go"]
			directories: ["testdata"]
		}
	}
	scripts: [{
		name:    "package-files"
		path:    "script/check_canopy_package_files.py"
		version: 1
	}]
}]
