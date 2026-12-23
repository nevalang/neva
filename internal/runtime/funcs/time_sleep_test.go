package funcs

import (
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
	"github.com/stretchr/testify/require"
)

// TestTimeAfterSignalsAfterDuration checks the normal path: a short duration
// elapses and the node emits its signal.
func TestTimeAfterSignalsAfterDuration(t *testing.T) {
	t.Parallel()

	ports, inChans, outChans := newIO([]string{"dur"}, []string{"sig"})
	handler, err := (timeAfter{}).Create(ports, nil)
	require.NoError(t, err)
	cancel, done := runHandler(handler)
	t.Cleanup(func() { waitForHandler(t, cancel, done) })

	inChans["dur"] <- runtime.OrderedMsg{Msg: messages.NewIntMsg(int64(time.Millisecond))}

	select {
	case <-outChans["sig"]:
	case <-time.After(time.Second):
		t.Fatal("no signal after the duration elapsed")
	}
}

// TestTimeAfterStopsOnCancel checks that a stopping program does not wait for
// a pending long sleep.
func TestTimeAfterStopsOnCancel(t *testing.T) {
	t.Parallel()

	ports, inChans, outChans := newIO([]string{"dur"}, []string{"sig"})
	handler, err := (timeAfter{}).Create(ports, nil)
	require.NoError(t, err)
	cancel, done := runHandler(handler)

	inChans["dur"] <- runtime.OrderedMsg{Msg: messages.NewIntMsg(int64(time.Hour))}

	waitForHandler(t, cancel, done)
	require.Empty(t, outChans["sig"])
}

// TestTimeDelayForwardsDataAfterDuration checks the normal path: the data
// message is forwarded once a short duration elapses.
func TestTimeDelayForwardsDataAfterDuration(t *testing.T) {
	t.Parallel()

	ports, inChans, outChans := newIO([]string{"dur", "data"}, []string{"res"})
	handler, err := (timeDelay{}).Create(ports, nil)
	require.NoError(t, err)
	cancel, done := runHandler(handler)
	t.Cleanup(func() { waitForHandler(t, cancel, done) })

	sendInOrder(t, inChans, []string{"dur", "data"}, map[string]messages.Msg{
		"dur":  messages.NewIntMsg(int64(time.Millisecond)),
		"data": messages.NewStringMsg("x"),
	})
	assertOutputEquals(t, outChans, "res", messages.NewStringMsg("x"), []string{"dur", "data"})
}

// TestTimeDelayStopsOnCancel checks that a stopping program does not wait for
// a pending long delay, and the delayed data is dropped.
func TestTimeDelayStopsOnCancel(t *testing.T) {
	t.Parallel()

	ports, inChans, outChans := newIO([]string{"dur", "data"}, []string{"res"})
	handler, err := (timeDelay{}).Create(ports, nil)
	require.NoError(t, err)
	cancel, done := runHandler(handler)

	sendInOrder(t, inChans, []string{"dur", "data"}, map[string]messages.Msg{
		"dur":  messages.NewIntMsg(int64(time.Hour)),
		"data": messages.NewStringMsg("x"),
	})

	waitForHandler(t, cancel, done)
	require.Empty(t, outChans["res"])
}
