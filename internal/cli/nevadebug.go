package cli

import (
	"fmt"
	"os"
	"strings"
)

// nevaDebugEnv holds developer switches for the compiler. Like GODEBUG, it is a
// comma-separated list of key=value settings, so a new switch extends this one
// variable instead of adding a CLI flag.
const nevaDebugEnv = "NEVADEBUG"

// nevaDebug is the parsed NEVADEBUG value. The zero value disables every switch.
type nevaDebug struct {
	// validation makes the Go backend emit runtime.DebugValidation, which checks
	// that the generated program graph is fully connected before it runs.
	validation bool
	// types makes irgen and the Go backend emit runtime port type descriptors
	// and validate every sent message against its port's declared Neva type.
	types bool
}

// nevaDebugFromEnv reads and parses NEVADEBUG for a command that compiles.
func nevaDebugFromEnv() (nevaDebug, error) {
	return parseNevaDebug(os.Getenv(nevaDebugEnv))
}

// parseNevaDebug parses "key=value[,key=value...]" with values 0 or 1. Empty
// entries are skipped and a later setting overrides an earlier one, as in
// GODEBUG. Unlike GODEBUG, an unknown key is an error, so a typo cannot
// silently leave a check disabled.
func parseNevaDebug(value string) (nevaDebug, error) {
	var settings nevaDebug

	for entry := range strings.SplitSeq(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		key, rawValue, found := strings.Cut(entry, "=")
		if !found {
			return nevaDebug{}, fmt.Errorf("%s: setting %q must have the form key=value", nevaDebugEnv, entry)
		}

		var enabled bool
		switch rawValue {
		case "0":
		case "1":
			enabled = true
		default:
			return nevaDebug{}, fmt.Errorf("%s: setting %q must be 0 or 1, got %q", nevaDebugEnv, key, rawValue)
		}

		switch key {
		case "validation":
			settings.validation = enabled
		case "types":
			settings.types = enabled
		default:
			return nevaDebug{}, fmt.Errorf("%s: unknown setting %q (known settings: validation, types)", nevaDebugEnv, key)
		}
	}

	return settings, nil
}
