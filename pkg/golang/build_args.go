package golang

// BuildOptions configures optional flags for `go build`.
type BuildOptions struct {
	PGO string
}

// ReleaseBuildArgs returns standardized `go build` args for end-user artifacts.
// Flags are intentionally centralized to avoid drift across CLI/backends and
// to keep binaries compact and reproducible by default.
func ReleaseBuildArgs(outputPath, target string, opts BuildOptions) []string {
	args := []string{
		"build",
		"-trimpath",       // remove host-specific paths from debug metadata
		"-buildvcs=false", // do not embed VCS metadata into produced artifacts
		"-ldflags",
		"-s -w", // strip debug/symbol data to reduce binary size
	}
	if opts.PGO != "" {
		args = append(args, "-pgo="+opts.PGO)
	}
	return append(args, "-o", outputPath, target)
}
