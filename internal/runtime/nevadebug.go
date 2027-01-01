// File nevadebug.go implements opt-in language-developer runtime invariant
// checks enabled via NEVADEBUG (currently msg_immutability and goroutine_leaks).
// These checks are for Neva compiler/runtime developers and are distinct from
// user-facing program tracing (interceptors.go / trace.go).

package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nevalang/neva/internal/runtime/messages"
)

// DefaultLeakGracePeriod is how long RunWithNevaDebug waits after cancellation
// for node goroutines to exit before reporting a goroutine leak. 200ms is long
// enough for well-behaved ctx-aware nodes to unwind under CI load without
// stalling test runs when a node genuinely ignores ctx.Done().
const DefaultLeakGracePeriod = 200 * time.Millisecond

// NevaDebugConfig configures runtime-side NEVADEBUG checks for a single run.
// This struct lives in internal/runtime (separately from golang.NevaDebug)
// because internal/runtime is embedded standalone into generated Go binaries
// and cannot import compiler packages; it also carries runtime-only knobs
// (Output and LeakGracePeriod) used by tests. The zero value disables every
// check.
type NevaDebugConfig struct {
	Output          io.Writer
	LeakGracePeriod time.Duration
	MsgImmutability bool
	GoroutineLeaks  bool
}

// immutEntry records the first-arriving structural hash (either from Sent or
// Received) for an in-flight composite message until its counterpart arrives.
type immutEntry struct {
	addr     PortSlotAddr
	hash     uint64
	fromSend bool
}

// NevaDebugMonitor coordinates NEVADEBUG runtime invariant checks for one
// program run.
type NevaDebugMonitor struct {
	immutEntries map[uint64]immutEntry
	cfg          NevaDebugConfig
	immutMu      sync.Mutex
}

// NewNevaDebugMonitor creates a NevaDebugMonitor for the given configuration.
func NewNevaDebugMonitor(cfg NevaDebugConfig) *NevaDebugMonitor {
	monitor := &NevaDebugMonitor{cfg: cfg}
	if cfg.MsgImmutability {
		monitor.immutEntries = make(map[uint64]immutEntry)
	}
	return monitor
}

// WrapInterceptor wraps base with active port-level NEVADEBUG checks using the
// existing Interceptor contract (Sent and Received). When MsgImmutability is
// disabled, base is returned unchanged so port operations incur zero overhead.
//
//nolint:ireturn // Interceptor is the stable runtime transport contract.
func (m *NevaDebugMonitor) WrapInterceptor(base Interceptor) Interceptor {
	if m == nil || !m.cfg.MsgImmutability {
		return base
	}
	return &nevaDebugInterceptor{
		base:    base,
		monitor: m,
	}
}

// output returns the writer for NEVADEBUG diagnostics, defaulting to os.Stderr.
func (m *NevaDebugMonitor) output() io.Writer {
	if m != nil && m.cfg.Output != nil {
		return m.cfg.Output
	}
	return os.Stderr
}

// leakGracePeriod returns the configured goroutine-leak grace period, falling
// back to DefaultLeakGracePeriod when unset.
func (m *NevaDebugMonitor) leakGracePeriod() time.Duration {
	if m.cfg.LeakGracePeriod > 0 {
		return m.cfg.LeakGracePeriod
	}
	return DefaultLeakGracePeriod
}

// inportAddr extracts the PortAddr of either a single or array inport.
func inportAddr(port Inport) (PortAddr, bool) {
	if port.single != nil && port.single.addr != nil {
		return port.single.addr.PortAddr, true
	}
	if port.array != nil {
		return port.array.addr, true
	}
	return PortAddr{}, false
}

// outportAddr extracts the PortAddr of either a single or array outport.
func outportAddr(port Outport) (PortAddr, bool) {
	if port.single != nil && port.single.addr != nil {
		return port.single.addr.PortAddr, true
	}
	if port.array != nil && len(port.array.slotAddrs) > 0 {
		return port.array.slotAddrs[0].PortAddr, true
	}
	return PortAddr{}, false
}

// checkImmutability pairs the structural hash observed in Sent and Received
// for the same OrderedMsg.index. Because Sent and Received run concurrently on
// unbuffered channels (before either Send or Receive returns to node code),
// whichever side arrives first records its hash and the second side verifies
// and removes the entry. Canceled sends never invoke Sent or Received, so no
// stale entries are left behind.
func (m *NevaDebugMonitor) checkImmutability(addr PortSlotAddr, ordered OrderedMsg, fromSend bool) {
	if !messages.IsComposite(ordered.Msg) {
		return
	}

	actual := messages.Hash(ordered.Msg)

	m.immutMu.Lock()
	peer, ok := m.immutEntries[ordered.index]
	if !ok {
		m.immutEntries[ordered.index] = immutEntry{
			addr:     addr,
			hash:     actual,
			fromSend: fromSend,
		}
		m.immutMu.Unlock()
		return
	}
	delete(m.immutEntries, ordered.index)
	m.immutMu.Unlock()

	if actual == peer.hash {
		return
	}

	sendHash, recvHash := peer.hash, actual
	receiver := addr
	if fromSend {
		sendHash, recvHash = actual, peer.hash
		receiver = peer.addr
	}

	var builder strings.Builder
	fmt.Fprintf(
		&builder,
		"[DEBUG] immutability violation on %s (msg #%d): payload was mutated in transit (send hash 0x%016x != receive hash 0x%016x)",
		formatPortSlotAddr(receiver),
		ordered.index,
		sendHash,
		recvHash,
	)
	diag := builder.String()
	_, _ = fmt.Fprintln(m.output(), diag)
	panic(diag)
}

// nevaDebugInterceptor wraps an Interceptor to run NEVADEBUG port checks while
// forwarding all trace events to base.
type nevaDebugInterceptor struct {
	base    Interceptor
	monitor *NevaDebugMonitor
}

// Sent checks message immutability on the send side and forwards to base.
func (d *nevaDebugInterceptor) Sent(ctx context.Context, sender PortSlotAddr, ordered OrderedMsg) {
	d.monitor.checkImmutability(sender, ordered, true)
	d.base.Sent(ctx, sender, ordered)
}

// Received checks message immutability on the receive side and forwards to base.
func (d *nevaDebugInterceptor) Received(ctx context.Context, receiver PortSlotAddr, ordered OrderedMsg) OrderedMsg {
	d.monitor.checkImmutability(receiver, ordered, false)
	return d.base.Received(ctx, receiver, ordered)
}

// RunWithNevaDebug executes prog with the enabled NEVADEBUG checks in monitor.
func RunWithNevaDebug(
	ctx context.Context,
	prog Program,
	registry map[string]FuncCreator,
	monitor *NevaDebugMonitor,
) (int, error) {
	_, exitCode, err := callWithNevaDebug(ctx, prog, registry, messages.NewStructMsg(nil), monitor)
	return exitCode, err
}

// CallWithNevaDebug executes one request-response round-trip with the enabled
// NEVADEBUG checks in monitor.
//
//nolint:ireturn // Matches runtime.Call contract.
func CallWithNevaDebug(
	ctx context.Context,
	prog Program,
	registry map[string]FuncCreator,
	input messages.Msg,
	monitor *NevaDebugMonitor,
) (messages.Msg, int, error) {
	orderedOut, exitCode, err := callWithNevaDebug(ctx, prog, registry, input, monitor)
	if err != nil || exitCode != 0 {
		return nil, exitCode, err
	}
	return orderedOut.Msg, 0, nil
}

// callWithNevaDebug runs one program round-trip while tracking per-node
// goroutine completion for leak detection when monitor is non-nil.
func callWithNevaDebug(
	ctx context.Context,
	prog Program,
	registry map[string]FuncCreator,
	input messages.Msg,
	monitor *NevaDebugMonitor,
) (OrderedMsg, int, error) {
	if monitor == nil {
		return call(ctx, prog, registry, input)
	}

	ctx, cancel := context.WithCancelCause(ctx)
	ctx = contextWithCancelFunc(ctx, cancel)
	// Files opened by this run belong to it and are closed when it ends.
	fileHandles := NewFileHandles()
	ctx = contextWithFileHandles(ctx, fileHandles)

	handlers, err := createHandlers(prog.FuncCalls, registry)
	if err != nil {
		cancel(nil)
		return OrderedMsg{}, 0, err
	}

	nodeLabels := make([]string, len(prog.FuncCalls))
	finished := make([]atomic.Bool, len(prog.FuncCalls))
	for idx, call := range prog.FuncCalls {
		nodeLabels[idx] = formatNodeLabel(call, idx)
	}

	stopResult := make(chan OrderedMsg, 1)
	go func() {
		out, _ := prog.Stop.Receive(ctx)
		cancel(nil)
		stopResult <- out
	}()

	funcsFinished := startNevaDebugHandlers(ctx, handlers, finished)

	prog.Start.Send(ctx, input)

	leakErr := waitForNevaDebugShutdown(ctx, funcsFinished, finished, nodeLabels, monitor)
	if leakErr != nil {
		return OrderedMsg{}, 0, leakErr
	}

	// Every node has returned, so no node can still use a file closed here.
	fileHandles.closeRemaining()

	out := <-stopResult

	if exitCode, ok := programExitCodeFromCause(context.Cause(ctx)); ok {
		return OrderedMsg{}, exitCode, nil
	}

	return out, 0, nil
}

// startNevaDebugHandlers launches every node handler in its own goroutine,
// marking finished[idx] upon return, and closes the returned channel once all
// handlers have exited.
func startNevaDebugHandlers(
	ctx context.Context,
	handlers []func(context.Context),
	finished []atomic.Bool,
) <-chan struct{} {
	funcsFinished := make(chan struct{})
	go func() {
		var group sync.WaitGroup
		for idx := range handlers {
			routine := handlers[idx]
			group.Go(func() {
				defer finished[idx].Store(true)
				routine(ctx)
			})
		}
		group.Wait()
		close(funcsFinished)
	}()
	return funcsFinished
}

// waitForNevaDebugShutdown waits for all node handlers to exit, enforcing the
// leak grace period after ctx cancellation when GoroutineLeaks is enabled.
func waitForNevaDebugShutdown(
	ctx context.Context,
	funcsFinished <-chan struct{},
	finished []atomic.Bool,
	nodeLabels []string,
	monitor *NevaDebugMonitor,
) error {
	if !monitor.cfg.GoroutineLeaks {
		<-funcsFinished
		return nil
	}

	select {
	case <-funcsFinished:
		return nil
	case <-ctx.Done():
	}

	timer := time.NewTimer(monitor.leakGracePeriod())
	defer timer.Stop()

	select {
	case <-funcsFinished:
		return nil
	case <-timer.C:
		return reportLeakedNodes(finished, nodeLabels, monitor)
	}
}

// reportLeakedNodes formats and writes a diagnostic listing every node handler
// that failed to exit within the grace period.
func reportLeakedNodes(finished []atomic.Bool, nodeLabels []string, monitor *NevaDebugMonitor) error {
	leaked := make([]string, 0)
	for idx := range finished {
		if !finished[idx].Load() {
			leaked = append(leaked, nodeLabels[idx])
		}
	}
	if len(leaked) == 0 {
		return nil
	}

	var builder strings.Builder
	fmt.Fprintf(
		&builder,
		"[DEBUG] goroutine leak detected after %s (%d leaked node(s)):",
		monitor.leakGracePeriod(),
		len(leaked),
	)
	for _, label := range leaked {
		fmt.Fprintf(&builder, "\n  - %s", label)
	}
	diag := builder.String()
	_, _ = fmt.Fprintln(monitor.output(), diag)
	return errors.New(diag)
}

// formatNodeLabel produces a human-readable identifier ("<path> (ref: <ref>)")
// for goroutine leak diagnostics.
func formatNodeLabel(call FuncCall, idx int) string {
	path := nodePathFromIO(call.IO)
	if path == "" {
		return "node#" + strconv.Itoa(idx) + " (ref: " + call.Ref + ")"
	}
	return path + " (ref: " + call.Ref + ")"
}

// nodePathFromIO infers a node's logical graph path from its first inport or
// outport address.
func nodePathFromIO(runtimeIO IO) string {
	for _, inport := range runtimeIO.In.ports {
		if addr, ok := inportAddr(inport); ok {
			return normalizeNodePath(addr.Path)
		}
	}
	for _, outport := range runtimeIO.Out.ports {
		if addr, ok := outportAddr(outport); ok {
			return normalizeNodePath(addr.Path)
		}
	}
	return ""
}

// normalizeNodePath strips trailing "/in" or "/out" port-direction suffixes so
// diagnostics identify the node itself.
func normalizeNodePath(path string) string {
	path = strings.TrimSuffix(path, "/in")
	path = strings.TrimSuffix(path, "/out")
	return path
}

// formatPortSlotAddr renders a PortSlotAddr as "path:port" or "path:port[idx]".
func formatPortSlotAddr(addr PortSlotAddr) string {
	if addr.Index == nil {
		return addr.Path + ":" + addr.Port
	}
	return addr.Path + ":" + addr.Port + "[" + strconv.FormatUint(uint64(*addr.Index), 10) + "]"
}
