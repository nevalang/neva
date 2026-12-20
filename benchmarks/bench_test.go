package benchmarks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nevalang/neva/pkg/e2e"
	nevaos "github.com/nevalang/neva/pkg/os"
)

// baselinePkg runs the per-item loop of the atomic tier with a pass-through
// handler, so its ns/item is the cost of the loop itself.
const baselinePkg = "atomic/streams_map"

// itemProgram is a built benchmark binary and the number of stream items one
// run processes; items is 0 for a program timed as a whole run. usesMapLoop is
// true when the program runs its component inside the shared streams.Map loop.
type itemProgram struct {
	path        string
	items       int
	usesMapLoop bool
}

// BenchmarkRuntimeE2E benchmarks precompiled runtime programs by data type path.
// Every iteration runs one process. A program that declares `const items int`
// processes that many stream items per run and reports ns/item, which excludes
// process start. When it also runs its component inside the shared streams.Map
// loop, it reports net-ns/item, which excludes the loop measured by baselinePkg.
func BenchmarkRuntimeE2E(b *testing.B) {
	// Build the CLI once and reuse it for all benchmark programs.
	repoRoot := e2e.FindRepoRoot(b)
	nevaBin := e2e.BuildNevaBinary(b, repoRoot)

	benchPkgs, err := discoverBenchmarkPkgs(repoRoot)
	if err != nil {
		b.Fatalf("discover runtime benchmark packages: %v", err)
	}

	baseline := buildItemProgram(b, repoRoot, nevaBin, baselinePkg)
	for _, benchPkg := range benchPkgs {
		benchName := strings.ReplaceAll(benchPkg, string(filepath.Separator), "_")
		b.Run(benchName, func(b *testing.B) {
			// Build the benchmark program once outside timed iterations.
			prog := buildItemProgram(b, repoRoot, nevaBin, benchPkg)
			if !prog.usesMapLoop || benchPkg == baselinePkg {
				benchmarkProgram(b, prog, itemProgram{})
				return
			}
			benchmarkProgram(b, prog, baseline)
		})
	}
}

// buildItemProgram builds one benchmark package and reads its per-item metadata.
func buildItemProgram(b *testing.B, repoRoot, nevaBin, pkgName string) itemProgram {
	b.Helper()

	items, usesMapLoop, err := programMeta(filepath.Join(repoRoot, "benchmarks", pkgName, "main.neva"))
	if err != nil {
		b.Fatalf("read benchmark metadata: %v", err)
	}
	return itemProgram{
		path:        buildProgramOnce(b, repoRoot, nevaBin, pkgName),
		items:       items,
		usesMapLoop: usesMapLoop,
	}
}

// benchmarkProgram times runs of prog and, for a per-item program, reports
// ns/item. Given a baseline, it runs the baseline after every timed run with
// the timer stopped and reports the difference as net-ns/item. Alternating the
// two programs cancels drift in machine load, which separate benchmarks would
// turn into a difference between them.
func benchmarkProgram(b *testing.B, prog, baseline itemProgram) {
	b.Helper()

	var baselineTime time.Duration
	for b.Loop() {
		runProgramBinary(b, prog.path)
		if baseline.path != "" {
			b.StopTimer()
			start := time.Now()
			runProgramBinary(b, baseline.path)
			baselineTime += time.Since(start)
			b.StartTimer()
		}
	}

	if prog.items == 0 {
		return
	}
	perItem := float64(b.Elapsed().Nanoseconds()) / float64(b.N*prog.items)
	b.ReportMetric(perItem, "ns/item")
	if baseline.path != "" {
		baselinePerItem := float64(baselineTime.Nanoseconds()) / float64(b.N*baseline.items)
		b.ReportMetric(perItem-baselinePerItem, "net-ns/item")
	}
}

// TestBenchmarksCompile checks that every benchmark program still compiles.
// CI runs it on every change; it generates Go code but skips the Go build and
// the timed runs, so it is fast and catches benchmarks broken by language or
// standard-library changes.
func TestBenchmarksCompile(t *testing.T) {
	repoRoot := e2e.FindRepoRoot(t)
	nevaBin := e2e.BuildNevaBinary(t, repoRoot)

	benchPkgs, err := discoverBenchmarkPkgs(repoRoot)
	if err != nil {
		t.Fatalf("discover runtime benchmark packages: %v", err)
	}

	for _, benchPkg := range benchPkgs {
		t.Run(strings.ReplaceAll(benchPkg, string(filepath.Separator), "_"), func(t *testing.T) {
			buildBenchmarkPkg(t, repoRoot, nevaBin, benchPkg, "--target", "go")
		})
	}
}

// itemsConstRe matches the per-run item count a benchmark program declares.
var itemsConstRe = regexp.MustCompile(`(?m)^const items int = (\d+)$`)

// programMeta reads the item count a benchmark program processes per run (0
// when it measures one whole run) and whether it runs its component inside the
// shared streams.Map loop measured by baselinePkg.
func programMeta(mainPath string) (int, bool, error) {
	src, err := os.ReadFile(mainPath)
	if err != nil {
		return 0, false, fmt.Errorf("read %s: %w", mainPath, err)
	}
	match := itemsConstRe.FindSubmatch(src)
	if match == nil {
		return 0, false, nil
	}
	items, err := strconv.Atoi(string(match[1]))
	if err != nil || items <= 0 {
		return 0, false, fmt.Errorf("%s: invalid item count %q", mainPath, match[1])
	}
	return items, bytes.Contains(src, []byte("streams.Map")), nil
}

// discoverBenchmarkPkgs finds all benchmark packages under benchmark tiers.
//
//nolint:gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func discoverBenchmarkPkgs(repoRoot string) ([]string, error) {
	benchmarksRoot := filepath.Join(repoRoot, "benchmarks")
	pkgs := make([]string, 0, 64)

	for _, group := range []string{"atomic", "simple", "complex"} {
		groupRoot := filepath.Join(benchmarksRoot, group)
		if _, statErr := os.Stat(groupRoot); errors.Is(statErr, os.ErrNotExist) {
			// Allow partial rollout where only one group is landed.
			continue
		}

		walkErr := filepath.WalkDir(groupRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || d.Name() != "main.neva" {
				return nil
			}

			pkgDir := filepath.Dir(path)
			relDir, relErr := filepath.Rel(benchmarksRoot, pkgDir)
			if relErr != nil {
				return fmt.Errorf("resolve relative package dir for %q: %w", path, relErr)
			}
			pkgs = append(pkgs, relDir)
			return nil
		})
		if walkErr != nil {
			//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			return nil, walkErr
		}
	}

	sort.Strings(pkgs)
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no benchmark packages found under %s", benchmarksRoot)
	}
	return pkgs, nil
}

// buildProgramOnce prepares an isolated module and compiles one benchmark package.
func buildProgramOnce(b *testing.B, repoRoot, nevaBin, pkgName string) string {
	b.Helper()

	moduleDir := buildBenchmarkPkg(b, repoRoot, nevaBin, pkgName)
	return filepath.Join(moduleDir, "output")
}

// buildBenchmarkPkg copies one benchmark package into an isolated module,
// runs `neva build` on it with extraArgs, and returns the module directory.
func buildBenchmarkPkg(tb testing.TB, repoRoot, nevaBin, pkgName string, extraArgs ...string) string {
	tb.Helper()

	// e2e.BuildNevaBinary caches the shared CLI, but each benchmark fixture still
	// needs its own compiled output binary because the input package differs.
	// Create an isolated temp module workspace for one benchmark package.
	tmpDir := tb.TempDir()
	homeDir := filepath.Join(tmpDir, "home")
	moduleDir := filepath.Join(tmpDir, "bench-module")
	progDir := filepath.Join(moduleDir, pkgName)
	if err := e2e.PrepareIsolatedNevaHome(repoRoot, homeDir); err != nil {
		tb.Fatalf("prepare benchmark home: %v", err)
	}

	// Copy benchmark module config plus the whole benchmark package fixture tree.
	configPath := filepath.Join(repoRoot, "benchmarks", "neva.yml")
	configInfo, err := os.Stat(configPath)
	if err != nil {
		tb.Fatalf("stat benchmark module config: %v", err)
	}
	if err := nevaos.CopyFile(configPath, filepath.Join(moduleDir, "neva.yml"), configInfo.Mode()); err != nil {
		tb.Fatalf("copy benchmark module config: %v", err)
	}
	if err := nevaos.CopyDir(filepath.Join(repoRoot, "benchmarks", pkgName), progDir); err != nil {
		tb.Fatalf("copy benchmark package fixture: %v", err)
	}

	// Compile the benchmark program.
	args := append([]string{"build"}, extraArgs...)
	args = append(args, pkgName)
	//nolint:noctx // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	buildProg := exec.Command(nevaBin, args...)
	buildProg.Dir = moduleDir
	// The isolated HOME keeps the Neva home separate, but Go derives its build
	// and module caches from HOME too. Keep the real ones, otherwise every
	// benchmark is built from a cold cache.
	buildProg.Env = append(os.Environ(), "HOME="+homeDir)
	buildProg.Env = append(buildProg.Env, goCacheEnv(tb)...)
	// Unlike e2e.Run, benchmarks never enable NEVADEBUG=graph_wiring=1: it emits a
	// graph-connectivity check into the program and so changes what is measured.
	// An empty value also overrides one inherited from the developer's shell.
	buildProg.Env = append(buildProg.Env, "NEVADEBUG=")
	if output, err := buildProg.CombinedOutput(); err != nil {
		tb.Fatalf("build benchmark program: %v\n%s", err, output)
	}

	return moduleDir
}

// goCacheEnv returns GOCACHE and GOMODCACHE as resolved for the real HOME.
func goCacheEnv(tb testing.TB) []string {
	tb.Helper()

	//nolint:noctx // Short local query of the Go toolchain configuration.
	out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		tb.Fatalf("go env GOCACHE GOMODCACHE: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		tb.Fatalf("unexpected go env output: %q", out)
	}
	return []string{"GOCACHE=" + lines[0], "GOMODCACHE=" + lines[1]}
}

// runProgramBinary executes one precompiled benchmark binary.
func runProgramBinary(b *testing.B, progPath string) {
	b.Helper()

	// #nosec G204 -- benchmark executes a fixed local binary built during setup.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, progPath)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			b.Fatalf("run benchmark program timed out: %s", progPath)
		}
		b.Fatalf("run benchmark program %s: %v", progPath, err)
	}
}
