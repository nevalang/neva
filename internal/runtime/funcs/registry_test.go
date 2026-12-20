package funcs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// registry_test.go checks that the registry and the standard library agree.

// stdDir is the standard-library source tree relative to this package.
const stdDir = "../../../std"

// pendingExterns lists `#extern` names that an open pull request registers.
// Remove an entry once its pull request is merged; the test fails until then.
//
//nolint:gochecknoglobals // Test-only table.
var pendingExterns = map[string]string{
	"map_len":    "nevalang/neva#1228",
	"string_len": "nevalang/neva#1228",
}

// externDirective matches an `#extern(name)` directive on its own line.
var externDirective = regexp.MustCompile(`^#extern\(([a-z][a-z0-9_]*)\)$`) //nolint:gochecknoglobals // Test-only pattern.

// TestRegistryCoversEveryStdExtern fails when a std component names a runtime
// function that the registry lacks, which would panic at program start.
func TestRegistryCoversEveryStdExtern(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	externs := collectStdExterns(t)
	if len(externs) == 0 {
		t.Fatalf("found no #extern directives under %s", stdDir)
	}

	for name, locations := range externs {
		_, registered := registry[name]
		pr, pending := pendingExterns[name]
		switch {
		case pending && registered:
			t.Errorf("%q is registered now; remove it from pendingExterns (%s)", name, pr)
		case !pending && !registered:
			t.Errorf("#extern(%s) has no registry entry; used at %s", name, strings.Join(locations, ", "))
		}
	}

	for name := range pendingExterns {
		if _, used := externs[name]; !used {
			t.Errorf("pendingExterns entry %q is not used by any std component", name)
		}
	}
}

// TestRegistryHasNoUnusedEntries fails when a registry entry is not named by
// any std component, so dead runtime functions do not accumulate.
func TestRegistryHasNoUnusedEntries(t *testing.T) {
	t.Parallel()

	externs := collectStdExterns(t)
	for name := range NewRegistry() {
		if _, used := externs[name]; !used {
			t.Errorf("registry entry %q is not referenced by any #extern in std", name)
		}
	}
}

// collectStdExterns maps every `#extern` name in std to its file:line uses.
func collectStdExterns(t *testing.T) map[string][]string {
	t.Helper()

	stdFS := os.DirFS(stdDir)
	externs := map[string][]string{}
	err := fs.WalkDir(stdFS, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || filepath.Ext(path) != ".neva" {
			return walkErr
		}

		data, err := fs.ReadFile(stdFS, path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		collectFileExterns(t, path, string(data), externs)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", stdDir, err)
	}

	for name := range externs {
		slices.Sort(externs[name])
	}
	return externs
}

// collectFileExterns adds the `#extern` names of one std file to externs.
func collectFileExterns(t *testing.T, path, source string, externs map[string][]string) {
	t.Helper()

	for i, line := range strings.Split(source, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "#extern") {
			continue
		}
		match := externDirective.FindStringSubmatch(line)
		if match == nil {
			t.Errorf("%s:%d: unrecognized #extern directive %q", path, i+1, line)
			continue
		}
		externs[match[1]] = append(externs[match[1]], path+":"+strconv.Itoa(i+1))
	}
}
