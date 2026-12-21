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

	violations, err := analyzeFuncsDir(".")
	if err != nil {
		t.Fatalf("analyze internal/runtime/funcs: %v", err)
	}

	known := map[knownViolationKey]string{
		{file: "regexp_submatch.go", rule: ruleErrPortType}:               "tracked in PR #1313 (fix/std-audit-bugs)",
		{file: "scanln.go", rule: ruleNoBlockingWithoutCtx}:               "tracked in PR #1310 (fix/stdin-cancellation)",
		{file: "http.go", rule: ruleNoBlockingWithoutCtx}:                 "tracked in fix/runtime-io-cancellation",
		{file: "time_delay.go", rule: ruleNoBlockingWithoutCtx}:           "tracked in fix/runtime-io-cancellation",
		{file: "time_sleep.go", rule: ruleNoBlockingWithoutCtx}:           "tracked in fix/runtime-io-cancellation",
		{file: "file_read_all_handle.go", rule: ruleNoResAndErrSamePath}:  "tracked in PR #1313 (fix/std-audit-bugs)",
		{file: "file_write_all_handle.go", rule: ruleNoResAndErrSamePath}: "tracked in PR #1313 (fix/std-audit-bugs)",
		{file: "image_encode.go", rule: ruleNoResAndErrSamePath}:          "tracked in fix/image-encode",
		{file: "image_new.go", rule: ruleNoResAndErrSamePath}:             "tracked in PR #1313 (fix/std-audit-bugs)",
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

	violations, err := analyzeSnippet(src)
	if err != nil {
		t.Fatalf("analyzeSnippet failed: %v", err)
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
		_, ok := in.Receive(ctx)
		if !ok {
			return
		}
		if err := errors.New("fail"); err != nil {
			if !errOut.Send(ctx, errFromErr(err)) {
				return
			}
		}
		if !resOut.Send(ctx, messages.NewIntMsg(1)) {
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
		_, ok := in.Receive(ctx)
		if !ok {
			return
		}
		if err := errors.New("fail"); err != nil {
			if !errOut.Send(ctx, errFromErr(err)) {
				return
			}
			continue
		}
		if !resOut.Send(ctx, messages.NewIntMsg(1)) {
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
