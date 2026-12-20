package funcs

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// TestRegexpSubmatchInvalidPatternSendsErrorStruct checks that an invalid
// pattern produces a Neva `error` struct on `err` and nothing on `res`.
func TestRegexpSubmatchInvalidPatternSendsErrorStruct(t *testing.T) {
	t.Parallel()

	io, inputs, outputs := newIO([]string{"regexp", "data"}, []string{"res", "err"})
	handler, err := (regexpSubmatch{}).Create(io, nil)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { handler(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	go func() { inputs["regexp"] <- runtime.OrderedMsg{Msg: messages.NewStringMsg("a(")} }()
	go func() { inputs["data"] <- runtime.OrderedMsg{Msg: messages.NewStringMsg("abc")} }()

	select {
	case got := <-outputs["err"]:
		text := got.Struct().Get("text").Str()
		if !strings.Contains(text, "missing closing )") {
			t.Fatalf("error text = %q", text)
		}
	case <-time.After(time.Second):
		t.Fatal("expected error output")
	}
	select {
	case <-outputs["res"]:
		t.Fatal("unexpected result")
	case <-time.After(20 * time.Millisecond):
	}
}
