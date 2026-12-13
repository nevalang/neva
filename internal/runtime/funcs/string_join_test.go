package funcs

import (
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func TestStringJoin(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		sep   string
		want  string
		items []string
	}{
		{name: "empty stream", sep: ",", want: "", items: nil},
		{name: "single item", sep: ",", want: "a", items: []string{"a"}},
		{name: "several items", sep: ", ", want: "a, b, c", items: []string{"a", "b", "c"}},
		{name: "leading empty item", sep: ",", want: ",a", items: []string{"", "a"}},
		{name: "only empty items", sep: ",", want: ",,", items: []string{"", "", ""}},
		{name: "empty separator", sep: "", want: "ab", items: []string{"a", "b"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checkStringJoin(t, tt.sep, tt.items, tt.want)
		})
	}
}

// checkStringJoin sends two identical streams in a row, which also checks that
// state is reset between them.
func checkStringJoin(t *testing.T, sep string, items []string, want string) {
	t.Helper()

	io, inChans, outChans := newIO([]string{"data", "sep"}, []string{"res"})
	handler, err := (stringJoin{}).Create(io, nil)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	cancel, done := runHandler(handler)
	defer func() {
		cancel()
		<-done
	}()

	for range 2 {
		inChans["sep"] <- runtime.OrderedMsg{Msg: messages.NewStringMsg(sep)}
		sendStringStream(inChans["data"], items)

		select {
		case got := <-outChans["res"]:
			if got.Str() != want {
				t.Fatalf("result = %q, want %q", got.Str(), want)
			}
		case <-time.After(time.Second):
			t.Fatal("no result")
		}
	}
}

func sendStringStream(ch chan<- runtime.OrderedMsg, items []string) {
	ch <- runtime.OrderedMsg{Msg: messages.NewStreamOpenMsg()}
	for _, item := range items {
		ch <- runtime.OrderedMsg{Msg: messages.NewStreamDataMsg(messages.NewStringMsg(item))}
	}
	ch <- runtime.OrderedMsg{Msg: messages.NewStreamCloseMsg()}
}
