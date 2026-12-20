package funcs

import (
	"context"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
	"github.com/stretchr/testify/require"
)

// causes_test.go checks that runtime functions name the received messages a
// sent message is derived from, so dataflow traces do not stop at them.

// TestUnaryValueFuncsTraceInput checks that a single-input value function
// names its input as the only cause of its result.
func TestUnaryValueFuncsTraceInput(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		creator runtime.FuncCreator
		input   messages.Msg
	}{
		"bytes_from_string":         {bytesFromString{}, messages.NewStringMsg("a")},
		"errors_new":                {errorsNew{}, messages.NewStringMsg("a")},
		"float_from_int":            {floatFromInt{}, messages.NewIntMsg(1)},
		"format_bool":               {formatBool{}, messages.NewBoolMsg(true)},
		"int_from_float":            {intFromFloat{}, messages.NewFloatMsg(1)},
		"itoa":                      {itoa{}, messages.NewIntMsg(1)},
		"list_len":                  {listlen{}, messages.NewListMsg([]messages.Msg{messages.NewIntMsg(1)})},
		"not":                       {not{}, messages.NewBoolMsg(true)},
		"string_from_int_codepoint": {stringFromIntCodepoint{}, messages.NewIntMsg(97)},
		"strings_from_bytes":        {stringsFromBytes{}, messages.NewBytesMsg([]byte("a"))},
		"strings_to_lower":          {stringsToLower{}, messages.NewStringMsg("A")},
		"strings_to_upper":          {stringsToUpper{}, messages.NewStringMsg("a")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ports, input, output := newUnaryIO()
			tracer := runtime.TracerFromIO(ports)
			startTestHandler(t, tc.creator, ports)

			cause := sendTracked(t, context.Background(), tracer, runtime.PortAddr{Path: "src/out", Port: "res"}, tc.input, input)
			assertHopCauseIndexes(t, tracer, receiveTraced(t, tracer, output), []runtime.OrderedMsg{cause})
		})
	}
}

// TestListToStreamTracesEveryFrame checks that Open, every Data and Close of
// an emitted stream are caused by the list they come from.
func TestListToStreamTracesEveryFrame(t *testing.T) {
	t.Parallel()

	ports, input, output := newUnaryIO()
	tracer := runtime.TracerFromIO(ports)
	startTestHandler(t, listToStream{}, ports)

	list := messages.NewListMsg([]messages.Msg{messages.NewIntMsg(1), messages.NewIntMsg(2)})
	cause := sendTracked(t, context.Background(), tracer, runtime.PortAddr{Path: "src/out", Port: "res"}, list, input)
	for range 4 {
		assertHopCauseIndexes(t, tracer, receiveTraced(t, tracer, output), []runtime.OrderedMsg{cause})
	}
}

// TestStringJoinTracesSeparatorAndClose checks that a joined string is caused
// by its separator and by the Close frame that completes the stream.
func TestStringJoinTracesSeparatorAndClose(t *testing.T) {
	t.Parallel()

	ports, inputs, outputs := newIO([]string{"data", "sep"}, []string{"res"})
	tracer := runtime.TracerFromIO(ports)
	startTestHandler(t, stringJoin{}, ports)

	ctx := context.Background()
	src := runtime.PortAddr{Path: "src/out", Port: "res"}
	sep := sendTracked(t, ctx, tracer, runtime.PortAddr{Path: "src/out", Port: "sep"}, messages.NewStringMsg(","), inputs["sep"])
	sendTracked(t, ctx, tracer, src, messages.NewStreamOpenMsg(), inputs["data"])
	sendTracked(t, ctx, tracer, src, messages.NewStreamDataMsg(messages.NewStringMsg("a")), inputs["data"])
	closeFrame := sendTracked(t, ctx, tracer, src, messages.NewStreamCloseMsg(), inputs["data"])

	res := receiveTraced(t, tracer, outputs["res"])
	require.Equal(t, "a", res.Str())
	assertHopCauseIndexes(t, tracer, res, []runtime.OrderedMsg{sep, closeFrame})
}

// startTestHandler runs a runtime function until the test ends.
func startTestHandler(t *testing.T, creator runtime.FuncCreator, ports runtime.IO) {
	t.Helper()

	handler, err := creator.Create(ports, nil)
	require.NoError(t, err)

	cancel, done := runHandler(handler)
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// receiveTraced returns the next sent message once the tracer has recorded
// its hop; a sender records the hop only after the channel send completes.
func receiveTraced(t *testing.T, tracer *runtime.Tracer, output chan runtime.OrderedMsg) runtime.OrderedMsg {
	t.Helper()

	var msg runtime.OrderedMsg
	select {
	case msg = <-output:
	case <-time.After(time.Second):
		t.Fatal("no message was sent")
	}

	require.Eventually(t, func() bool {
		hop, ok := tracer.HopByOrderedMsg(msg)
		return ok && hop.Sender != nil
	}, time.Second, time.Millisecond)

	return msg
}
