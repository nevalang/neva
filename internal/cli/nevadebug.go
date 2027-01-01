// File nevadebug.go parses the NEVADEBUG environment variable for compiler and
// runtime developer diagnostics into golang.NevaDebug without duplicating the
// configuration struct across CLI and backend packages.

package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/nevalang/neva/internal/compiler/backend/golang"
	"github.com/nevalang/neva/internal/compiler/irgen"
)

// nevaDebugEnv holds developer switches for the compiler. Like GODEBUG, it is a
// comma-separated list of key=value settings, so a new switch extends this one
// variable instead of adding a CLI flag.
const nevaDebugEnv = "NEVADEBUG"

// irgenOptionsFromNevaDebug maps NEVADEBUG switches to IR generator options.
func irgenOptionsFromNevaDebug(d golang.NevaDebug) irgen.Options {
	return irgen.Options{
		PortTypes: d.PortTypes,
	}
}
// nevaDebugFromEnv reads and parses NEVADEBUG for a command that compiles.
func nevaDebugFromEnv() (golang.NevaDebug, error) {
	return parseNevaDebug(os.Getenv(nevaDebugEnv))
}

// parseNevaDebug parses "key=value[,key=value...]" with values 0 or 1. Empty
// entries are skipped and a later setting overrides an earlier one, as in
// GODEBUG. Unlike GODEBUG, an unknown key is an error, so a typo cannot
// silently leave a check disabled.
func parseNevaDebug(value string) (golang.NevaDebug, error) {
	var settings golang.NevaDebug

	for entry := range strings.SplitSeq(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		key, rawValue, found := strings.Cut(entry, "=")
		if !found {
			return golang.NevaDebug{}, fmt.Errorf("%s: setting %q must have the form key=value", nevaDebugEnv, entry)
		}

		var enabled bool
		switch rawValue {
		case "0":
		case "1":
			enabled = true
		default:
			return golang.NevaDebug{}, fmt.Errorf("%s: setting %q must be 0 or 1, got %q", nevaDebugEnv, key, rawValue)
		}

		if err := applyNevaDebugSetting(&settings, key, enabled); err != nil {
			return golang.NevaDebug{}, err
		}
	}

	return settings, nil
}

// applyNevaDebugSetting updates the matching field on settings for one parsed
// NEVADEBUG key, returning an error for unknown keys.
func applyNevaDebugSetting(settings *golang.NevaDebug, key string, enabled bool) error {
	switch key {
	case "graph_wiring":
		settings.GraphWiring = enabled
	case "msg_immutability":
		settings.MsgImmutability = enabled
	case "goroutine_leaks":
		settings.GoroutineLeaks = enabled
	case "port_types":
		settings.PortTypes = enabled
	default:
		return fmt.Errorf(
			"%s: unknown setting %q (known settings: graph_wiring, msg_immutability, goroutine_leaks, port_types)",
			nevaDebugEnv,
			key,
		)
	}
	return nil
}
