package funcs

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
	"github.com/stretchr/testify/require"
)

// TestHTTPGetReturnsResponse checks the normal path: the node emits the status
// code and body of a successful request.
func TestHTTPGetReturnsResponse(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte("hello")); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	t.Cleanup(srv.Close)

	ports, inChans, outChans := newIO([]string{"url"}, []string{"res", "err"})
	handler, err := (httpGet{}).Create(ports, nil)
	require.NoError(t, err)
	cancel, done := runHandler(handler)
	t.Cleanup(func() { waitForHandler(t, cancel, done) })

	inChans["url"] <- runtime.OrderedMsg{Msg: messages.NewStringMsg(srv.URL)}

	select {
	case got := <-outChans["res"]:
		require.True(t, messages.Equal(got.Msg, respMsg(http.StatusOK, []byte("hello"))))
	case got := <-outChans["err"]:
		t.Fatalf("unexpected error output: %v", got.Msg)
	case <-time.After(time.Second):
		t.Fatal("no response output")
	}
}

// TestHTTPGetStopsOnCancel checks that a stopping program does not wait for a
// slow server, whether it stalls before the headers or in the middle of the body.
func TestHTTPGetStopsOnCancel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		sendHeaders bool
	}{
		{name: "waiting for headers", sendHeaders: false},
		{name: "reading body", sendHeaders: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, arrived := newStallingServer(t, tt.sendHeaders)

			ports, inChans, outChans := newIO([]string{"url"}, []string{"res", "err"})
			handler, err := (httpGet{}).Create(ports, nil)
			require.NoError(t, err)
			cancel, done := runHandler(handler)

			inChans["url"] <- runtime.OrderedMsg{Msg: messages.NewStringMsg(srv.URL)}
			select {
			case <-arrived:
			case <-time.After(time.Second):
				t.Fatal("request did not reach the server")
			}

			waitForHandler(t, cancel, done)
			require.Empty(t, outChans["res"])
			require.Empty(t, outChans["err"], "an aborted request must not be reported as a Neva error")
		})
	}
}

// newStallingServer starts a server that never finishes its response while the
// test runs. It optionally flushes headers first, so the client blocks in the
// body read instead of in the request itself. arrived is closed on the first request.
func newStallingServer(t *testing.T, sendHeaders bool) (*httptest.Server, <-chan struct{}) {
	t.Helper()

	arrived := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if sendHeaders {
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write([]byte("partial")); err != nil {
				t.Errorf("write partial body: %v", err)
			}
			if err := http.NewResponseController(w).Flush(); err != nil {
				t.Errorf("flush partial body: %v", err)
			}
		}
		close(arrived)
		<-release
	}))
	// Cleanups run in reverse order: release the handler first, because
	// srv.Close waits for outstanding requests.
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })

	return srv, arrived
}
