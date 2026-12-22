package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nevalang/neva/internal/runtime/messages"
)

const (
	// DefaultLeakGracePeriod is how long RunWithDebug waits after cancellation
	// for node goroutines to exit before reporting a goroutine leak.
	DefaultLeakGracePeriod = 200 * time.Millisecond

	// DefaultDeadlockCheckInterval is how often the deadlock watcher polls for
	// stalled port operations.
	DefaultDeadlockCheckInterval = 25 * time.Millisecond

	// DefaultDeadlockStallThreshold is how long all active nodes must remain
	// blocked on port operations with no port activity before reporting a
	// deadlock.
	DefaultDeadlockStallThreshold = 150 * time.Millisecond
)

// DebugConfig controls optional runtime invariant checks enabled via NEVADEBUG.
// The zero value disables every check.
type DebugConfig struct {
	Output                 io.Writer
	LeakGracePeriod        time.Duration
	DeadlockCheckInterval  time.Duration
	DeadlockStallThreshold time.Duration
	Immutability           bool
	Protocol               bool
	Leaks                  bool
	Deadlock               bool
}

// portHooks is an optional interface implemented only by the debug interceptor.
// Production builds use NoEffectInterceptor (or JSONLTraceFileWriter), neither
// of which implements portHooks, keeping the normal hot path free of debug
// bookkeeping.
type portHooks interface {
	BeforeSend(ctx context.Context, addr PortSlotAddr, ordered OrderedMsg) uint64
	AfterSend(ctx context.Context, token uint64, addr PortSlotAddr, ordered OrderedMsg, sent bool)
	BeforeReceive(ctx context.Context, addr PortSlotAddr) uint64
	AfterReceive(ctx context.Context, token uint64)
	BeforeSelect(ctx context.Context, addr PortAddr) uint64
	AfterSelect(ctx context.Context, token uint64)
}

type streamPortKey struct {
	path   string
	port   string
	idx    uint8
	hasIdx bool
}

func makeStreamPortKey(addr PortSlotAddr) streamPortKey {
	if addr.Index == nil {
		return streamPortKey{path: addr.Path, port: addr.Port}
	}
	return streamPortKey{path: addr.Path, port: addr.Port, idx: *addr.Index, hasIdx: true}
}

type portWait struct {
	since time.Time
	op    string
	addr  PortSlotAddr
}

// DebugMonitor coordinates NEVADEBUG runtime checks for one program run.
type DebugMonitor struct {
	// Pointer-bearing fields first for optimal GC pointer-scan footprint.
	immutHashes    map[uint64]uint64
	streamOutports map[PortAddr]struct{}
	streamInports  map[PortAddr]struct{}
	streamOpen     map[streamPortKey]bool
	portToNode     map[PortAddr]int
	waiting        map[uint64]portWait
	nodeWaiting    []int
	nodeFinished   []bool
	deadlockErr    error
	startAddr      PortAddr
	stopAddr       PortAddr
	cfg            DebugConfig
	nextWaitID     uint64
	activity       atomic.Uint64
	startWaiting   int
	stopWaiting    int
	immutMu        sync.Mutex
	protoMu        sync.Mutex
	deadlockMu     sync.Mutex
	startDone      bool
}

// NewDebugMonitor creates a DebugMonitor for the given configuration.
func NewDebugMonitor(cfg DebugConfig) *DebugMonitor {
	monitor := &DebugMonitor{cfg: cfg}
	if cfg.Immutability {
		monitor.immutHashes = make(map[uint64]uint64)
	}
	if cfg.Protocol {
		monitor.streamOutports = make(map[PortAddr]struct{})
		monitor.streamInports = make(map[PortAddr]struct{})
		monitor.streamOpen = make(map[streamPortKey]bool)
	}
	if cfg.Deadlock {
		monitor.portToNode = make(map[PortAddr]int)
		monitor.waiting = make(map[uint64]portWait)
	}
	return monitor
}

// WrapInterceptor wraps base with active port-level debug checks. When none of
// the port-level checks (immutability, protocol, deadlock) are enabled, base is
// returned unchanged.
//
//nolint:ireturn // Interceptor is the stable runtime transport contract.
func (m *DebugMonitor) WrapInterceptor(base Interceptor) Interceptor {
	if m == nil || (!m.cfg.Immutability && !m.cfg.Protocol && !m.cfg.Deadlock) {
		return base
	}
	return &debugInterceptor{
		base:    base,
		monitor: m,
	}
}

// AddStreamOutport registers addr as a stream-producing outport for protocol
// validation.
func (m *DebugMonitor) AddStreamOutport(addr PortAddr) {
	if m == nil || !m.cfg.Protocol {
		return
	}
	m.protoMu.Lock()
	m.streamOutports[addr] = struct{}{}
	m.protoMu.Unlock()
}

// AddStreamInport registers addr as a stream-consuming inport for protocol
// validation.
func (m *DebugMonitor) AddStreamInport(addr PortAddr) {
	if m == nil || !m.cfg.Protocol {
		return
	}
	m.protoMu.Lock()
	m.streamInports[addr] = struct{}{}
	m.protoMu.Unlock()
}

// DumpPorts formats the currently blocked port operations for diagnostics.
func (m *DebugMonitor) DumpPorts(reason string) string {
	return m.formatPortDump(reason)
}

func (m *DebugMonitor) output() io.Writer {
	if m != nil && m.cfg.Output != nil {
		return m.cfg.Output
	}
	return os.Stderr
}

func (m *DebugMonitor) leakGracePeriod() time.Duration {
	if m.cfg.LeakGracePeriod > 0 {
		return m.cfg.LeakGracePeriod
	}
	return DefaultLeakGracePeriod
}

func (m *DebugMonitor) deadlockCheckInterval() time.Duration {
	if m.cfg.DeadlockCheckInterval > 0 {
		return m.cfg.DeadlockCheckInterval
	}
	return DefaultDeadlockCheckInterval
}

func (m *DebugMonitor) deadlockStallThreshold() time.Duration {
	if m.cfg.DeadlockStallThreshold > 0 {
		return m.cfg.DeadlockStallThreshold
	}
	return DefaultDeadlockStallThreshold
}

// streamOutportRefs lists native runtime functions and their stream-producing
// outports.
//
//nolint:gochecknoglobals // Static metadata table for native stream producers.
var streamOutportRefs = map[string][]string{
	"array_port_to_stream": {"res"},
	"list_to_stream":       {"res"},
	"string_to_stream":     {"res"},
	"dict_to_stream":       {"res"},
	"stream_int_range":     {"res"},
	"stream_just":          {"res"},
	"stream_enumerate":     {"res"},
	"stream_zip":           {"res"},
	"stream_zip_many":      {"res"},
	"stream_product":       {"res"},
}

// streamInportRefs lists native runtime functions and their stream-consuming
// inports.
//
//nolint:gochecknoglobals // Static metadata table for native stream consumers.
var streamInportRefs = map[string][]string{
	"stream_to_list":   {"data"},
	"stream_to_dict":   {"data"},
	"stream_enumerate": {"data"},
	"stream_zip":       {"left", "right"},
	"stream_zip_many":  {"data"},
	"stream_product":   {"first", "second"},
	"strings_join":     {"data"},
	"image_new":        {"pixels"},
	"accumulator":      {"data"},
}

func (m *DebugMonitor) bindProgram(prog Program) {
	if m == nil {
		return
	}
	if m.cfg.Protocol {
		m.bindProtocolPorts(prog)
	}
	if m.cfg.Deadlock {
		m.bindDeadlockPorts(prog)
	}
}

func (m *DebugMonitor) bindProtocolPorts(prog Program) {
	m.protoMu.Lock()
	defer m.protoMu.Unlock()

	for _, call := range prog.FuncCalls {
		m.registerStreamOutportsLocked(call)
		m.registerStreamInportsLocked(call)
	}
}

func (m *DebugMonitor) registerStreamOutportsLocked(call FuncCall) {
	for _, name := range streamOutportRefs[call.Ref] {
		port, exists := call.IO.Out.ports[name]
		if !exists {
			continue
		}
		if addr, ok := outportAddr(port); ok {
			m.streamOutports[addr] = struct{}{}
		}
	}
}

func (m *DebugMonitor) registerStreamInportsLocked(call FuncCall) {
	for _, name := range streamInportRefs[call.Ref] {
		port, exists := call.IO.In.ports[name]
		if !exists {
			continue
		}
		if addr, ok := inportAddr(port); ok {
			m.streamInports[addr] = struct{}{}
		}
	}
}

func (m *DebugMonitor) bindDeadlockPorts(prog Program) {
	m.deadlockMu.Lock()
	defer m.deadlockMu.Unlock()

	m.startAddr = prog.Start.addr
	m.stopAddr = prog.Stop.addr
	m.nodeWaiting = make([]int, len(prog.FuncCalls))
	m.nodeFinished = make([]bool, len(prog.FuncCalls))
	for idx, call := range prog.FuncCalls {
		for _, inport := range call.IO.In.ports {
			if addr, ok := inportAddr(inport); ok {
				m.portToNode[addr] = idx
			}
		}
		for _, outport := range call.IO.Out.ports {
			if addr, ok := outportAddr(outport); ok {
				m.portToNode[addr] = idx
			}
		}
	}
}

func inportAddr(port Inport) (PortAddr, bool) {
	if port.single != nil {
		return port.single.addr, true
	}
	if port.array != nil {
		return port.array.addr, true
	}
	return PortAddr{}, false
}

func outportAddr(port Outport) (PortAddr, bool) {
	if port.single != nil {
		return port.single.addr, true
	}
	if port.array != nil {
		return port.array.addr, true
	}
	return PortAddr{}, false
}

func (m *DebugMonitor) recordSendHash(ordered OrderedMsg) {
	if !messages.IsComposite(ordered.Msg) {
		return
	}
	hash := messages.Hash(ordered.Msg)
	m.immutMu.Lock()
	m.immutHashes[ordered.index] = hash
	m.immutMu.Unlock()
}

func (m *DebugMonitor) discardSendHash(ordered OrderedMsg) {
	if !messages.IsComposite(ordered.Msg) {
		return
	}
	m.immutMu.Lock()
	delete(m.immutHashes, ordered.index)
	m.immutMu.Unlock()
}

func (m *DebugMonitor) verifyReceiveHash(receiver PortSlotAddr, ordered OrderedMsg) {
	if !messages.IsComposite(ordered.Msg) {
		return
	}
	m.immutMu.Lock()
	expected, ok := m.immutHashes[ordered.index]
	if ok {
		delete(m.immutHashes, ordered.index)
	}
	m.immutMu.Unlock()
	if !ok {
		return
	}

	actual := messages.Hash(ordered.Msg)
	if actual != expected {
		diag := fmt.Sprintf(
			"[DEBUG] immutability violation on %s (msg #%d): payload was mutated in transit (send hash 0x%016x != receive hash 0x%016x)",
			formatPortSlotAddr(receiver),
			ordered.index,
			expected,
			actual,
		)
		_, _ = fmt.Fprintln(m.output(), diag)
		panic(diag)
	}
}

func (m *DebugMonitor) checkStreamFrame(addr PortSlotAddr, direction string, msg messages.Msg, isOutport bool) {
	m.protoMu.Lock()
	var monitored bool
	if isOutport {
		_, monitored = m.streamOutports[addr.PortAddr]
	} else {
		_, monitored = m.streamInports[addr.PortAddr]
	}
	if !monitored {
		m.protoMu.Unlock()
		return
	}

	key := makeStreamPortKey(addr)
	isOpen := m.streamOpen[key]
	violation := validateStreamTransition(msg, isOpen)
	if violation == "" {
		switch {
		case messages.IsStreamOpen(msg):
			m.streamOpen[key] = true
		case messages.IsStreamClose(msg):
			m.streamOpen[key] = false
		}
		m.protoMu.Unlock()
		return
	}
	m.protoMu.Unlock()

	diag := fmt.Sprintf(
		"[DEBUG] stream protocol violation on %s (%s): %s",
		formatPortSlotAddr(addr),
		direction,
		violation,
	)
	_, _ = fmt.Fprintln(m.output(), diag)
	panic(diag)
}

func validateStreamTransition(msg messages.Msg, isOpen bool) string {
	unionMsg, ok := messages.AsUnion(msg)
	if !ok {
		return fmt.Sprintf("expected stream<T> union frame, got %T", msg)
	}

	switch {
	case messages.IsStreamOpen(msg):
		if unionMsg.Data() != nil {
			return "stream Open frame must not carry a payload"
		}
		if isOpen {
			return "duplicate stream Open frame while stream is already open"
		}
		return ""
	case messages.IsStreamData(msg):
		if !isOpen {
			return "stream Data frame received before Open (or after Close)"
		}
		if unionMsg.Data() == nil {
			return "stream Data frame is missing its payload"
		}
		return ""
	case messages.IsStreamClose(msg):
		if unionMsg.Data() != nil {
			return "stream Close frame must not carry a payload"
		}
		if !isOpen {
			return "stream Close frame without matching Open"
		}
		return ""
	default:
		return fmt.Sprintf("unexpected stream union tag %q (expected Open, Data, or Close)", unionMsg.Tag())
	}
}

func (m *DebugMonitor) enterWait(operation string, addr PortSlotAddr) uint64 {
	m.activity.Add(1)

	m.deadlockMu.Lock()
	m.nextWaitID++
	token := m.nextWaitID
	m.waiting[token] = portWait{
		op:    operation,
		addr:  addr,
		since: time.Now(),
	}
	m.adjustWaitCountLocked(addr.PortAddr, 1)
	m.deadlockMu.Unlock()

	return token
}

func (m *DebugMonitor) leaveWait(token uint64) {
	if token == 0 {
		return
	}
	m.activity.Add(1)

	m.deadlockMu.Lock()
	if wait, ok := m.waiting[token]; ok {
		delete(m.waiting, token)
		m.adjustWaitCountLocked(wait.addr.PortAddr, -1)
	}
	m.deadlockMu.Unlock()
}

func (m *DebugMonitor) adjustWaitCountLocked(addr PortAddr, delta int) {
	if addr == m.startAddr {
		m.startWaiting += delta
		return
	}
	if addr == m.stopAddr {
		m.stopWaiting += delta
		return
	}
	if nodeIdx, ok := m.portToNode[addr]; ok && nodeIdx >= 0 && nodeIdx < len(m.nodeWaiting) {
		m.nodeWaiting[nodeIdx] += delta
	}
}

func (m *DebugMonitor) markStartDone() {
	if m == nil || !m.cfg.Deadlock {
		return
	}
	m.activity.Add(1)
	m.deadlockMu.Lock()
	m.startDone = true
	m.deadlockMu.Unlock()
}

func (m *DebugMonitor) markNodeFinished(idx int) {
	if m == nil || !m.cfg.Deadlock {
		return
	}
	m.activity.Add(1)
	m.deadlockMu.Lock()
	if idx >= 0 && idx < len(m.nodeFinished) {
		m.nodeFinished[idx] = true
	}
	m.deadlockMu.Unlock()
}

func (m *DebugMonitor) isAllStalled() bool {
	m.deadlockMu.Lock()
	defer m.deadlockMu.Unlock()

	if len(m.waiting) == 0 {
		return false
	}
	if m.stopWaiting <= 0 {
		return false
	}
	if !m.startDone && m.startWaiting <= 0 {
		return false
	}
	for idx := range m.nodeFinished {
		if !m.nodeFinished[idx] && m.nodeWaiting[idx] <= 0 {
			return false
		}
	}
	return true
}

func (m *DebugMonitor) formatPortDump(reason string) string {
	m.deadlockMu.Lock()
	waits := make([]portWait, 0, len(m.waiting))
	for _, wait := range m.waiting {
		waits = append(waits, wait)
	}
	aliveNodes := 0
	for _, done := range m.nodeFinished {
		if !done {
			aliveNodes++
		}
	}
	m.deadlockMu.Unlock()

	sort.Slice(waits, func(leftIdx, rightIdx int) bool {
		left := formatPortSlotAddr(waits[leftIdx].addr)
		right := formatPortSlotAddr(waits[rightIdx].addr)
		if left != right {
			return left < right
		}
		return waits[leftIdx].op < waits[rightIdx].op
	})

	now := time.Now()
	var builder strings.Builder
	fmt.Fprintf(&builder, "[DEBUG] %s (%d active node(s), %d blocked port operation(s)):", reason, aliveNodes, len(waits))
	for _, wait := range waits {
		elapsed := now.Sub(wait.since).Round(time.Millisecond)
		fmt.Fprintf(&builder, "\n  - %-7s %s (waiting %s)", wait.op, formatPortSlotAddr(wait.addr), elapsed)
	}
	return builder.String()
}

func (m *DebugMonitor) watchDeadlock(ctx context.Context, cancel context.CancelCauseFunc) {
	ticker := time.NewTicker(m.deadlockCheckInterval())
	defer ticker.Stop()

	sigquitCh, stopSignals := subscribeSIGQUIT()
	defer stopSignals()

	threshold := m.deadlockStallThreshold()
	lastActivity := m.activity.Load()
	var stallStart time.Time

	for {
		select {
		case <-ctx.Done():
			return
		case <-sigquitCh:
			_, _ = fmt.Fprintln(m.output(), m.formatPortDump("SIGQUIT port state dump"))
		case now := <-ticker.C:
			curActivity := m.activity.Load()
			if curActivity != lastActivity || !m.isAllStalled() {
				lastActivity = curActivity
				stallStart = time.Time{}
				continue
			}
			if stallStart.IsZero() {
				stallStart = now
				continue
			}
			if now.Sub(stallStart) >= threshold {
				dump := m.formatPortDump("deadlock detected")
				_, _ = fmt.Fprintln(m.output(), dump)
				err := errors.New(dump)
				m.deadlockMu.Lock()
				m.deadlockErr = err
				m.deadlockMu.Unlock()
				cancel(err)
				return
			}
		}
	}
}

func (m *DebugMonitor) recordedDeadlockErr() error {
	if m == nil || !m.cfg.Deadlock {
		return nil
	}
	m.deadlockMu.Lock()
	defer m.deadlockMu.Unlock()
	return m.deadlockErr
}

// debugInterceptor implements both Interceptor and portHooks, forwarding
// trace events to base while running enabled NEVADEBUG checks.
type debugInterceptor struct {
	base    Interceptor
	monitor *DebugMonitor
}

func (d *debugInterceptor) BeforeSend(_ context.Context, addr PortSlotAddr, ordered OrderedMsg) uint64 {
	if d.monitor.cfg.Immutability {
		d.monitor.recordSendHash(ordered)
	}
	if d.monitor.cfg.Deadlock {
		return d.monitor.enterWait("Send", addr)
	}
	return 0
}

func (d *debugInterceptor) AfterSend(
	_ context.Context,
	token uint64,
	_ PortSlotAddr,
	ordered OrderedMsg,
	sent bool,
) {
	if d.monitor.cfg.Deadlock {
		d.monitor.leaveWait(token)
	}
	if !sent && d.monitor.cfg.Immutability {
		d.monitor.discardSendHash(ordered)
	}
}

func (d *debugInterceptor) BeforeReceive(_ context.Context, addr PortSlotAddr) uint64 {
	if d.monitor.cfg.Deadlock {
		return d.monitor.enterWait("Receive", addr)
	}
	return 0
}

func (d *debugInterceptor) AfterReceive(_ context.Context, token uint64) {
	if d.monitor.cfg.Deadlock {
		d.monitor.leaveWait(token)
	}
}

func (d *debugInterceptor) BeforeSelect(_ context.Context, addr PortAddr) uint64 {
	if d.monitor.cfg.Deadlock {
		return d.monitor.enterWait("Select", PortSlotAddr{PortAddr: addr})
	}
	return 0
}

func (d *debugInterceptor) AfterSelect(_ context.Context, token uint64) {
	if d.monitor.cfg.Deadlock {
		d.monitor.leaveWait(token)
	}
}

func (d *debugInterceptor) Sent(ctx context.Context, sender PortSlotAddr, ordered OrderedMsg, hop TraceHop) {
	if d.monitor.cfg.Protocol {
		d.monitor.checkStreamFrame(sender, "send", ordered.Msg, true)
	}
	d.base.Sent(ctx, sender, ordered, hop)
}

func (d *debugInterceptor) Received(ctx context.Context, receiver PortSlotAddr, ordered OrderedMsg) OrderedMsg {
	if d.monitor.cfg.Immutability {
		d.monitor.verifyReceiveHash(receiver, ordered)
	}
	if d.monitor.cfg.Protocol {
		d.monitor.checkStreamFrame(receiver, "receive", ordered.Msg, false)
	}
	return d.base.Received(ctx, receiver, ordered)
}

// RunWithDebug executes prog with the enabled NEVADEBUG checks in monitor.
func RunWithDebug(
	ctx context.Context,
	prog Program,
	registry map[string]FuncCreator,
	monitor *DebugMonitor,
) (int, error) {
	_, exitCode, err := callWithDebug(ctx, prog, registry, messages.NewStructMsg(nil), monitor)
	return exitCode, err
}

// CallWithDebug executes one request-response round-trip with the enabled
// NEVADEBUG checks in monitor.
//
//nolint:ireturn // Matches runtime.Call contract.
func CallWithDebug(
	ctx context.Context,
	prog Program,
	registry map[string]FuncCreator,
	input messages.Msg,
	monitor *DebugMonitor,
) (messages.Msg, int, error) {
	orderedOut, exitCode, err := callWithDebug(ctx, prog, registry, input, monitor)
	if err != nil || exitCode != 0 {
		return nil, exitCode, err
	}
	return orderedOut.Msg, 0, nil
}

func callWithDebug(
	ctx context.Context,
	prog Program,
	registry map[string]FuncCreator,
	input messages.Msg,
	monitor *DebugMonitor,
) (OrderedMsg, int, error) {
	if monitor == nil {
		return call(ctx, prog, registry, input)
	}

	monitor.bindProgram(prog)

	ctx, cancel := context.WithCancelCause(ctx)
	ctx = contextWithCancelFunc(ctx, cancel)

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

	var watchDone chan struct{}
	if monitor.cfg.Deadlock {
		watchDone = make(chan struct{})
		go func() {
			defer close(watchDone)
			monitor.watchDeadlock(ctx, cancel)
		}()
	}

	stopResult := make(chan OrderedMsg, 1)
	go func() {
		out, _ := prog.Stop.Receive(ctx)
		cancel(nil)
		stopResult <- out
	}()

	funcsFinished := startDebugHandlers(ctx, handlers, finished, monitor)

	prog.Start.Send(ctx, input)
	monitor.markStartDone()

	leakErr := waitForDebugShutdown(ctx, funcsFinished, finished, nodeLabels, monitor)

	if watchDone != nil {
		cancel(nil)
		<-watchDone
	}

	if deadlockErr := monitor.recordedDeadlockErr(); deadlockErr != nil {
		return OrderedMsg{}, 0, deadlockErr
	}
	if leakErr != nil {
		return OrderedMsg{}, 0, leakErr
	}

	out := <-stopResult

	if exitCode, ok := programExitCodeFromCause(context.Cause(ctx)); ok {
		return OrderedMsg{}, exitCode, nil
	}

	return out, 0, nil
}

func startDebugHandlers(
	ctx context.Context,
	handlers []func(context.Context),
	finished []atomic.Bool,
	monitor *DebugMonitor,
) <-chan struct{} {
	funcsFinished := make(chan struct{})
	go func() {
		var group sync.WaitGroup
		for idx := range handlers {
			routine := handlers[idx]
			group.Go(func() {
				defer func() {
					finished[idx].Store(true)
					monitor.markNodeFinished(idx)
				}()
				routine(ctx)
			})
		}
		group.Wait()
		close(funcsFinished)
	}()
	return funcsFinished
}

func waitForDebugShutdown(
	ctx context.Context,
	funcsFinished <-chan struct{},
	finished []atomic.Bool,
	nodeLabels []string,
	monitor *DebugMonitor,
) error {
	if !monitor.cfg.Leaks {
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

func reportLeakedNodes(finished []atomic.Bool, nodeLabels []string, monitor *DebugMonitor) error {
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

func formatNodeLabel(call FuncCall, idx int) string {
	path := nodePathFromIO(call.IO)
	if path == "" {
		return fmt.Sprintf("node#%d (ref: %s)", idx, call.Ref)
	}
	return fmt.Sprintf("%s (ref: %s)", path, call.Ref)
}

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

func normalizeNodePath(path string) string {
	path = strings.TrimSuffix(path, "/in")
	path = strings.TrimSuffix(path, "/out")
	return path
}

func formatPortSlotAddr(addr PortSlotAddr) string {
	if addr.Index == nil {
		return fmt.Sprintf("%s:%s", addr.Path, addr.Port)
	}
	return fmt.Sprintf("%s:%s[%d]", addr.Path, addr.Port, *addr.Index)
}
