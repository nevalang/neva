package funcs_test

import (
	"fmt"
	"strings"
	"testing"
)

// knownViolationKey identifies a pre-existing violation on main that is tracked
// by a separate fix PR. The test fails both on any new violation and on any
// stale entry here once the corresponding PR merges.
type knownViolationKey struct {
	file string
	rule string
}

func TestRuntimeFuncsInvariants(t *testing.T) {
	t.Parallel()

	violations, err := analyzeRuntimePackages(".")
	if err != nil {
		t.Fatalf("analyze internal/runtime packages: %v", err)
	}

	known := map[knownViolationKey]string{
		{file: "funcs/regexp_submatch.go", rule: ruleErrPortType}:               "tracked in PR #1313 (fix/std-audit-bugs)",
		{file: "funcs/scanln.go", rule: ruleNoBlockingWithoutCtx}:               "tracked in PR #1310 (fix/stdin-cancellation)",
		{file: "funcs/file_read_all_handle.go", rule: ruleNoResAndErrSamePath}:  "tracked in PR #1313 (fix/std-audit-bugs)",
		{file: "funcs/file_write_all_handle.go", rule: ruleNoResAndErrSamePath}: "tracked in PR #1313 (fix/std-audit-bugs)",
		{file: "funcs/image_new.go", rule: ruleNoResAndErrSamePath}:             "tracked in PR #1313 (fix/std-audit-bugs)",
		{file: "funcs/utils.go", rule: ruleNoFmtSprintHotPath}:                  "panic/termination trace formatting helpers only",
		{file: "messages/string.go", rule: ruleNoFmtSprintHotPath}:              "pre-existing StringRegexpSubmatch conversion",
		{file: "runtime/program.go", rule: ruleResliceWithoutClear}:             "Select zeroes elements individually before reslicing; _select runs on empty buf",
		{file: "runtime/trace.go", rule: ruleNoFmtSprintHotPath}:                "tracked in PR #1324 (fix/tracer-memory)",
		// Pre-existing missing-causes violations on main; tracked for follow-up cleanup.
		{file: "funcs/args.go", rule: ruleMissingCauses}:                  "trigger-only OS func (sigIn -> os.Args); causes not yet wired",
		{file: "funcs/arr_port_to_stream.go", rule: ruleMissingCauses}:    "stream framing without causes; follow-up to PR #1315",
		{file: "funcs/cond.go", rule: ruleMissingCauses}:                  "dataMsg typed as messages.Msg and ifMsg omitted as cause",
		{file: "funcs/dotenv_load.go", rule: ruleMissingCauses}:           "I/O func; causes not yet wired",
		{file: "funcs/file_close.go", rule: ruleMissingCauses}:            "I/O func; causes not yet wired",
		{file: "funcs/file_create.go", rule: ruleMissingCauses}:           "I/O func; causes not yet wired",
		{file: "funcs/file_open.go", rule: ruleMissingCauses}:             "I/O func; causes not yet wired",
		{file: "funcs/file_read_all.go", rule: ruleMissingCauses}:         "I/O func; causes not yet wired",
		{file: "funcs/file_read_all_handle.go", rule: ruleMissingCauses}:  "I/O func; causes not yet wired",
		{file: "funcs/file_stdio.go", rule: ruleMissingCauses}:            "trigger-only stdio handle func (sigIn -> handle); causes not yet wired",
		{file: "funcs/file_write_all_handle.go", rule: ruleMissingCauses}: "I/O func; causes not yet wired",
		{file: "funcs/http.go", rule: ruleMissingCauses}:                  "I/O func; causes not yet wired",
		{file: "funcs/image_encode.go", rule: ruleMissingCauses}:          "image I/O func; causes not yet wired",
		{file: "funcs/image_new.go", rule: ruleMissingCauses}:             "image constructor func; causes not yet wired",
		{file: "funcs/os_environ.go", rule: ruleMissingCauses}:            "trigger-only OS func (sigIn -> os.Environ); causes not yet wired",
		{file: "funcs/print.go", rule: ruleMissingCauses}:                 "errOut.Send omits received data cause",
		{file: "funcs/println.go", rule: ruleMissingCauses}:               "errOut.Send omits received dataMsg cause",
		{file: "funcs/scanln.go", rule: ruleMissingCauses}:                "I/O func (sigIn -> stdin); causes not yet wired",
		{file: "funcs/stream_product.go", rule: ruleMissingCauses}:        "stream product without causes; follow-up to PR #1315",
		{file: "funcs/stream_zip.go", rule: ruleMissingCauses}:            "stream zip without causes; follow-up to PR #1315",
		{file: "funcs/stream_zip_many.go", rule: ruleMissingCauses}:       "stream zip_many without causes; follow-up to PR #1315",
		{file: "funcs/time_sleep.go", rule: ruleMissingCauses}:            "timer func; sigOut.Send omits received dur cause",
		{file: "funcs/utils_os.go", rule: ruleMissingCauses}:              "OS helper loops; causes not yet wired",
		{file: "funcs/wait_group.go", rule: ruleMissingCauses}:            "sync func; sigOut.Send omits received causes",
		{file: "funcs/write_all.go", rule: ruleMissingCauses}:             "I/O func; causes not yet wired",
	}

	seenKnown := make(map[knownViolationKey]bool, len(known))
	var unexpected []string
	for _, found := range violations {
		key := knownViolationKey{file: found.file, rule: found.rule}
		if _, isKnown := known[key]; isKnown {
			seenKnown[key] = true
			continue
		}
		unexpected = append(unexpected, found.String())
	}

	if len(unexpected) > 0 {
		t.Errorf("unexpected runtime/funcs invariant violations:\n%s", strings.Join(unexpected, "\n"))
	}

	var stale []string
	for key, reason := range known {
		if !seenKnown[key] {
			stale = append(stale, fmt.Sprintf("%s [%s] (%s)", key.file, key.rule, reason))
		}
	}
	if len(stale) > 0 {
		t.Errorf("stale known-violation entries (fixed on main; remove from allowlist):\n%s", strings.Join(stale, "\n"))
	}
}

func assertSnippetViolations(t *testing.T, src string, wantRules ...string) {
	t.Helper()
	assertSnippetViolationsInPkg(t, funcsPkgPath, src, wantRules...)
}

func assertSnippetViolationsInPkg(t *testing.T, pkgPath, src string, wantRules ...string) {
	t.Helper()

	violations, err := analyzeSnippetInPkg(pkgPath, src)
	if err != nil {
		t.Fatalf("analyzeSnippetInPkg(%s) failed: %v", pkgPath, err)
	}

	gotRules := make([]string, 0, len(violations))
	for _, found := range violations {
		gotRules = append(gotRules, found.rule)
	}

	if len(gotRules) != len(wantRules) {
		t.Fatalf("got %d violations (%v), want %d (%v)\ndetails:\n%v", len(gotRules), gotRules, len(wantRules), wantRules, violations)
	}
	for idx := range wantRules {
		if gotRules[idx] != wantRules[idx] {
			t.Fatalf("violation %d: got rule %q, want %q\ndetails:\n%v", idx, gotRules[idx], wantRules[idx], violations)
		}
	}
}

func TestAnalyzerErrPortTyping(t *testing.T) {
	t.Parallel()

	t.Run("rejects raw string message on errOut", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"
	"errors"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func badErr(ctx context.Context, rio runtime.IO) {
	errOut, _ := rio.Out.Single("err")
	err := errors.New("boom")
	errOut.Send(ctx, messages.NewStringMsg(err.Error()))
}
`
		assertSnippetViolations(t, src, ruleErrPortType)
	})

	t.Run("rejects non-error message via local variable", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func badErrVar(ctx context.Context, errOut runtime.SingleOutport) {
	msg := messages.NewStringMsg("boom")
	errOut.Send(ctx, msg)
}
`
		assertSnippetViolations(t, src, ruleErrPortType)
	})

	t.Run("rejects arbitrary struct message on errOut", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func badStructErr(ctx context.Context, errOut runtime.SingleOutport) {
	errOut.Send(ctx, messages.NewStructMsg(nil))
}
`
		assertSnippetViolations(t, src, ruleErrPortType)
	})

	t.Run("accepts errFromErr errFromString and error helper", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"
	"errors"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func errFromErr(err error) messages.StructMsg {
	return messages.NewStructMsg(nil)
}

func errFromString(s string) messages.StructMsg {
	return messages.NewStructMsg(nil)
}

func goodErrs(ctx context.Context, rio runtime.IO) {
	errOut, _ := rio.Out.Single("err")
	resOut, _ := rio.Out.Single("res")
	if !errOut.Send(ctx, errFromErr(errors.New("boom"))) {
		return
	}
	_ = resOut
}

func goodErrVar(ctx context.Context, errOut runtime.SingleOutport) {
	msg := errFromString("boom")
	errOut.Send(ctx, msg)
}

func goodStringOnRes(ctx context.Context, rio runtime.IO) {
	resOut, _ := rio.Out.Single("res")
	resOut.Send(ctx, messages.NewStringMsg("ok"))
}
`
		assertSnippetViolations(t, src)
	})
}

func TestAnalyzerNoBlockingWithoutCtx(t *testing.T) {
	t.Parallel()

	t.Run("rejects fmt.Scanln time.Sleep and http.Get", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"fmt"
	"net/http"
	"time"
)

func blocking() {
	var s string
	_, _ = fmt.Scanln(&s)
	time.Sleep(time.Millisecond)
	_, _ = http.Get("https://example.com")
	_, _ = http.Post("https://example.com", "text/plain", nil)
	_, _ = http.Head("https://example.com")
	_, _ = http.PostForm("https://example.com", nil)
}
`
		assertSnippetViolations(
			t,
			src,
			ruleNoBlockingWithoutCtx,
			ruleNoBlockingWithoutCtx,
			ruleNoBlockingWithoutCtx,
			ruleNoBlockingWithoutCtx,
			ruleNoBlockingWithoutCtx,
			ruleNoBlockingWithoutCtx,
		)
	})

	t.Run("accepts ctx-aware timer http request and fmt.Sscanf", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

func nonBlocking(ctx context.Context) {
	var n int
	_, _ = fmt.Sscanf("42", "%d", &n)
	timer := time.NewTimer(time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com", nil)
	_, _ = http.DefaultClient.Do(req)
}
`
		assertSnippetViolations(t, src)
	})
}

func TestAnalyzerImmutableMessages(t *testing.T) {
	t.Parallel()

	t.Run("rejects index assignment delete and sort on messages containers", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"slices"
	"sort"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func mutateContainers(om runtime.OrderedMsg, b messages.BytesMsg, l messages.ListMsg, d messages.DictMsg) {
	raw := b.Bytes()
	raw[0] = 42

	om.Bytes()[0]++
	copy(raw, []byte{1})
	clear(raw)

	ints, _ := messages.ListAsInts(l)
	sub := ints[1:]
	slices.Sort(sub)

	strs := l.Strings()
	sort.Slice(strs, func(i, j int) bool { return strs[i] < strs[j] })

	m := d.Strings()
	m["k"] = "v"
	delete(m, "k")
}
`
		assertSnippetViolations(
			t,
			src,
			ruleImmutableMessages,
			ruleImmutableMessages,
			ruleImmutableMessages,
			ruleImmutableMessages,
			ruleImmutableMessages,
			ruleImmutableMessages,
			ruleImmutableMessages,
			ruleImmutableMessages,
		)
	})

	t.Run("accepts read-only access and mutations on local copies", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"slices"

	"github.com/nevalang/neva/internal/runtime/messages"
)

func safeAccess(b messages.BytesMsg, l messages.ListMsg, d messages.DictMsg) {
	raw := b.Bytes()
	buf := make([]byte, len(raw))
	copy(buf, raw)
	buf[0] = 1

	ints := slices.Clone(l.Ints())
	slices.Sort(ints)

	local := make(map[string]string, len(d.Strings()))
	for k, v := range d.Strings() {
		local[k] = v
	}
	delete(local, "k")
}
`
		assertSnippetViolations(t, src)
	})

	t.Run("rejects mutations on Untyped Dict DictAs and in runtime package", func(t *testing.T) {
		t.Parallel()
		src := `package runtime

import (
	"slices"
	"sort"

	"github.com/nevalang/neva/internal/runtime/messages"
)

func mutateInRuntime(msg messages.Msg, l messages.ListMsg, d messages.DictMsg) {
	untypedList := l.Untyped()
	untypedList[0] = msg

	untypedDict := msg.Dict().Untyped()
	untypedDict["k"] = msg

	strDict, _ := messages.DictAsStrings(d)
	delete(strDict, "k")

	slices.Reverse(l.Ints())
	sort.Float64s(l.Floats())
	sort.Sort(sort.StringSlice(l.Strings()))
}
`
		assertSnippetViolationsInPkg(
			t,
			runtimePkgPath,
			src,
			ruleImmutableMessages,
			ruleImmutableMessages,
			ruleImmutableMessages,
			ruleImmutableMessages,
			ruleImmutableMessages,
			ruleImmutableMessages,
		)
	})

	t.Run("allows mutations inside messages package itself", func(t *testing.T) {
		t.Parallel()
		src := `package messages

type ListMsg interface {
	Ints() []int64
}

func internalMutate(l ListMsg) {
	raw := l.Ints()
	raw[0] = 1
}
`
		assertSnippetViolationsInPkg(t, messagesPkgPath, src)
	})
}

func TestAnalyzerNoResAndErrSameBranch(t *testing.T) {
	t.Parallel()

	t.Run("rejects sending both res and err in same branch", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"
	"errors"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func errFromErr(err error) messages.StructMsg {
	return messages.NewStructMsg(nil)
}

func badDoubleSend(ctx context.Context, resOut, errOut runtime.SingleOutport) bool {
	if err := errors.New("fail"); err != nil {
		if !resOut.Send(ctx, messages.NewIntMsg(1)) {
			return false
		}
		return errOut.Send(ctx, errFromErr(err))
	}
	return resOut.Send(ctx, messages.NewIntMsg(1))
}
`
		assertSnippetViolations(t, src, ruleNoResAndErrSamePath)
	})

	t.Run("rejects missing continue after errOut.Send before resOut.Send", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"
	"errors"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func errFromErr(err error) messages.StructMsg {
	return messages.NewStructMsg(nil)
}

func badMissingContinue(ctx context.Context, in runtime.SingleInport, resOut, errOut runtime.SingleOutport) {
	for {
		msg, ok := in.Receive(ctx)
		if !ok {
			return
		}
		if err := errors.New("fail"); err != nil {
			if !errOut.Send(ctx, errFromErr(err), msg) {
				return
			}
		}
		if !resOut.Send(ctx, messages.NewIntMsg(1), msg) {
			return
		}
	}
}
`
		assertSnippetViolations(t, src, ruleNoResAndErrSamePath)
	})

	t.Run("accepts mutually exclusive res and err branches", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"
	"errors"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func errFromErr(err error) messages.StructMsg {
	return messages.NewStructMsg(nil)
}

func goodExclusive(ctx context.Context, in runtime.SingleInport, resOut, errOut runtime.SingleOutport) {
	for {
		msg, ok := in.Receive(ctx)
		if !ok {
			return
		}
		if err := errors.New("fail"); err != nil {
			if !errOut.Send(ctx, errFromErr(err), msg) {
				return
			}
			continue
		}
		if !resOut.Send(ctx, messages.NewIntMsg(1), msg) {
			return
		}
	}
}

func goodSendCancelCleanup(ctx context.Context, resOut, errOut runtime.SingleOutport) bool {
	if resOut.Send(ctx, messages.NewIntMsg(1)) {
		return true
	}
	errOut.Send(ctx, errFromErr(errors.New("cleanup failed")))
	return false
}
`
		assertSnippetViolations(t, src)
	})
}

func TestAnalyzerResliceWithoutClear(t *testing.T) {
	t.Parallel()

	t.Run("rejects reslicing pointer-containing slices without clear", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

type holder struct {
	buf []*int
}

type withStr struct {
	name string
}

func badReslices(
	ptrs []*int,
	strs []string,
	ifaces []any,
	maps []map[string]int,
	nested [][]int,
	chans []chan int,
	structs []withStr,
	h *holder,
) {
	ptrs = ptrs[:0]
	_ = ptrs
	sub := strs[:0]
	_ = sub
	ifaces = ifaces[0:0]
	_ = ifaces
	maps = maps[:0]
	_ = maps
	nested = nested[:0]
	_ = nested
	chans = chans[:0]
	_ = chans
	structs = structs[:0]
	_ = structs
	h.buf = h.buf[:0]
}
`
		assertSnippetViolations(
			t,
			src,
			ruleResliceWithoutClear,
			ruleResliceWithoutClear,
			ruleResliceWithoutClear,
			ruleResliceWithoutClear,
			ruleResliceWithoutClear,
			ruleResliceWithoutClear,
			ruleResliceWithoutClear,
			ruleResliceWithoutClear,
		)
	})

	t.Run("rejects reslice when slice is mutated after clear", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

func mutatedAfterClear(s []string) {
	clear(s)
	s = append(s, "x")
	s = s[:0]
	_ = s
}

func loopAfterClear(s []string) {
	clear(s)
	for range 1 {
		s = append(s, "x")
	}
	s = s[:0]
	_ = s
}
`
		assertSnippetViolations(t, src, ruleResliceWithoutClear, ruleResliceWithoutClear)
	})

	t.Run("accepts cleared pointer slices and value-only slices", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

type holder struct {
	buf []*int
}

type plain struct {
	a int64
	b [4]byte
}

func goodReslices(ptrs []*int, h *holder, ints []int64, bytes []byte, plains []plain, str string) {
	clear(ptrs)
	ptrs = ptrs[:0]
	_ = ptrs

	clear(h.buf)
	h.buf = h.buf[:0]

	ints = ints[:0]
	_ = ints
	bytes = bytes[:0]
	_ = bytes
	plains = plains[:0]
	_ = plains
	str = str[:0]
	_ = str
}
`
		assertSnippetViolations(t, src)
	})
}

func TestAnalyzerNoFmtSprintHotPath(t *testing.T) {
	t.Parallel()

	t.Run("rejects fmt.Sprint* in hot-path functions", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import "fmt"

func hotPath(n int) string {
	a := fmt.Sprint(n)
	b := fmt.Sprintf("%d", n)
	c := fmt.Sprintln(n)
	return a + b + c
}
`
		assertSnippetViolations(
			t,
			src,
			ruleNoFmtSprintHotPath,
			ruleNoFmtSprintHotPath,
			ruleNoFmtSprintHotPath,
		)
	})

	t.Run("accepts String Error panic and error constructors", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/nevalang/neva/internal/runtime/messages"
)

type customErr struct {
	code int
}

func (c customErr) String() string {
	return fmt.Sprintf("code=%d", c.code)
}

func (c customErr) Error() string {
	return fmt.Sprint(c.code)
}

func errFromString(s string) messages.StructMsg {
	return messages.NewStructMsg(nil)
}

func coldPaths(n int) (string, error) {
	if n < 0 {
		panic(fmt.Sprintf("negative: %d", n))
	}
	if n == 0 {
		_ = errFromString(fmt.Sprintf("zero: %d", n))
		return "", errors.New(fmt.Sprintf("zero: %d", n))
	}
	return strconv.Itoa(n), nil
}
`
		assertSnippetViolations(t, src)
	})
}

func TestAnalyzerNoReflect(t *testing.T) {
	t.Parallel()

	t.Run("rejects reflect import in funcs and messages", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import "reflect"

func badReflect(v any) reflect.Type {
	return reflect.TypeOf(v)
}
`
		assertSnippetViolationsInPkg(t, funcsPkgPath, src, ruleNoReflect)

		msgSrc := `package messages

import "reflect"

func badMsgReflect(v any) reflect.Type {
	return reflect.TypeOf(v)
}
`
		assertSnippetViolationsInPkg(t, messagesPkgPath, msgSrc, ruleNoReflect)
	})

	t.Run("allows reflect import in runtime package", func(t *testing.T) {
		t.Parallel()
		src := `package runtime

import "reflect"

func okRuntimeReflect(v any) reflect.Type {
	return reflect.TypeOf(v)
}
`
		assertSnippetViolationsInPkg(t, runtimePkgPath, src)
	})
}

func TestAnalyzerMissingCauses(t *testing.T) {
	t.Parallel()

	t.Run("rejects Send with 0 causes after Receive", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func badReceiveSend(ctx context.Context, in runtime.SingleInport, out runtime.SingleOutport) {
	for {
		msg, ok := in.Receive(ctx)
		if !ok {
			return
		}
		if !out.Send(ctx, messages.NewIntMsg(msg.Int()+1)) {
			return
		}
	}
}
`
		assertSnippetViolations(t, src, ruleMissingCauses)
	})

	t.Run("rejects Select Send and ArrayOutport Send and SendAll with 0 causes", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func badSelectAndArraySend(ctx context.Context, in *runtime.ArrayInport, out *runtime.ArrayOutport) {
	selected, ok := in.Select(ctx)
	if !ok {
		return
	}
	out.Send(ctx, 0, selected.OrderedMsg.Msg)
	out.SendAll(ctx, messages.NewIntMsg(1))
}

func badReceiveAllSend(ctx context.Context, in *runtime.ArrayInport, out runtime.SingleOutport) {
	var last messages.Msg
	if !in.ReceiveAll(ctx, func(_ int, ordered runtime.OrderedMsg) bool {
		last = ordered.Msg
		return true
	}) {
		return
	}
	out.Send(ctx, last)
}
`
		assertSnippetViolations(
			t,
			src,
			ruleMissingCauses,
			ruleMissingCauses,
			ruleMissingCauses,
		)
	})

	t.Run("rejects Send with 0 causes when input arrives via helper or OrderedMsg param", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func readHelper(ctx context.Context, in runtime.SingleInport) (messages.Msg, bool) {
	msg, ok := in.Receive(ctx)
	return msg.Msg, ok
}

func badViaHelper(ctx context.Context, in runtime.SingleInport, out runtime.SingleOutport) {
	msg, ok := readHelper(ctx, in)
	if !ok {
		return
	}
	out.Send(ctx, msg)
}

func badOrderedParam(ctx context.Context, msg runtime.OrderedMsg, out runtime.SingleOutport) {
	out.Send(ctx, msg.Msg)
}
`
		assertSnippetViolations(t, src, ruleMissingCauses, ruleMissingCauses)
	})

	t.Run("accepts explicit causes forwarded OrderedMsg and pure source funcs", func(t *testing.T) {
		t.Parallel()
		src := `package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func goodSingleCause(ctx context.Context, in runtime.SingleInport, out runtime.SingleOutport) {
	msg, ok := in.Receive(ctx)
	if !ok {
		return
	}
	out.Send(ctx, messages.NewIntMsg(msg.Int()+1), msg)
}

func goodMultiCauseAndSendAll(
	ctx context.Context,
	leftIn, rightIn runtime.SingleInport,
	arrOut *runtime.ArrayOutport,
) {
	leftMsg, ok := leftIn.Receive(ctx)
	if !ok {
		return
	}
	rightMsg, ok := rightIn.Receive(ctx)
	if !ok {
		return
	}
	arrOut.Send(ctx, 0, messages.NewIntMsg(1), leftMsg, rightMsg)
	arrOut.SendAll(ctx, messages.NewIntMsg(2), leftMsg, rightMsg)
}

func goodVariadicCauses(ctx context.Context, in *runtime.ArrayInport, out runtime.SingleOutport) {
	var causes []runtime.OrderedMsg
	if !in.ReceiveAll(ctx, func(_ int, ordered runtime.OrderedMsg) bool {
		causes = append(causes, ordered)
		return true
	}) {
		return
	}
	out.Send(ctx, messages.NewIntMsg(1), causes...)
}

func goodForwardedOrderedMsg(ctx context.Context, in runtime.SingleInport, out runtime.SingleOutport, arrOut *runtime.ArrayOutport) {
	msg, ok := in.Receive(ctx)
	if !ok {
		return
	}
	out.Send(ctx, msg)
	arrOut.SendAll(ctx, msg)
}

func goodPureSource(ctx context.Context, out runtime.SingleOutport) {
	out.Send(ctx, messages.NewIntMsg(42))
}
`
		assertSnippetViolations(t, src)
	})
}
