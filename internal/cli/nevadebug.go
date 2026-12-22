package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/nevalang/neva/internal/compiler/backend/golang"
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
	// immutability hashes composite messages on Send and verifies on Receive
	// that no code mutated the payload in transit.
	immutability bool
	// protocol validates stream<T> Open/Data*/Close frame transitions on
	// stream-producing and stream-consuming ports.
	protocol bool
	// leaks verifies that all node goroutines exit within a short grace period
	// after program cancellation.
	leaks bool
	// deadlock tracks blocking port operations and dumps waiting ports when the
	// program stalls or receives SIGQUIT.
	deadlock bool
}

func (d nevaDebug) backendOptions() golang.DebugOptions {
	return golang.DebugOptions{
		Validation:   d.validation,
		Immutability: d.immutability,
		Protocol:     d.protocol,
		Leaks:        d.leaks,
		Deadlock:     d.deadlock,
	}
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

		if err := applyNevaDebugSetting(&settings, key, enabled); err != nil {
			return nevaDebug{}, err
		}
	}

	return settings, nil
}

func applyNevaDebugSetting(settings *nevaDebug, key string, enabled bool) error {
	switch key {
	case "validation":
		settings.validation = enabled
	case "immutability":
		settings.immutability = enabled
	case "protocol":
		settings.protocol = enabled
	case "leaks":
		settings.leaks = enabled
	case "deadlock":
		settings.deadlock = enabled
	default:
		return fmt.Errorf(
			"%s: unknown setting %q (known settings: validation, immutability, protocol, leaks, deadlock)",
			nevaDebugEnv,
			key,
		)
	}
	return nil
}
