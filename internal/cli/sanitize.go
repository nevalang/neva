// This file defines the user-facing runtime sanitizer selection for build and run.
// Both commands accept an explicit list or the value none.

package cli

import (
	"fmt"
	"strings"

	"github.com/urfave/cli/v2"

	"github.com/nevalang/neva/internal/compiler/irgen"
)

const (
	sanitizeFlagName = "sanitize"
	runSanitizers    = "stream_protocol"
)

// sanitizerFlag declares the command's default selection and flag help.
func sanitizerFlag(defaultValue string) *cli.StringFlag {
	return &cli.StringFlag{
		Name:  sanitizeFlagName,
		Usage: "Comma-separated runtime sanitizer selection (stream_protocol), or none",
		Value: defaultValue,
	}
}

// sanitizerOptions adds user-selected sanitizer metadata to the IR options.
// An explicit selection replaces the command default.
func sanitizerOptions(value string, options irgen.Options) (irgen.Options, error) {
	if value == "none" {
		return options, nil
	}
	for name := range strings.SplitSeq(value, ",") {
		switch name {
		case "stream_protocol":
			options.StreamProtocol = true
		default:
			return irgen.Options{}, fmt.Errorf("--sanitize: unknown sanitizer %q (use stream_protocol or none)", name)
		}
	}
	return options, nil
}
