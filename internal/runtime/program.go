package runtime

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/nevalang/neva/internal/runtime/messages"
)

type Program struct {
	// for programmer start is inport and stop is outport, but for runtime it's inverted
	Start     *SingleOutport // Start must be inport of the first function
	Stop      *SingleInport  // Stop must be outport of the (one of the) terminator function(s)
	FuncCalls []FuncCall
}

type FuncCall struct {
	Config messages.Msg
	IO     IO
	Ref    string
}

type IO struct {
	In  Inports
	Out Outports
}

// TracerFromIO returns the runtime tracer bound to this IO wiring.
//
// This is a pragmatic bridge used by runtime funcs (for example runtime.Panic)
// to read the current dataflow trace from runtime state. It is intentionally
// wiring-based in the current implementation and may be redesigned later.
func TracerFromIO(runtimeIO IO) *Tracer {
	for _, inport := range runtimeIO.In.ports {
		if inport.single != nil {
			return inport.single.tracer
		}
		if inport.array != nil {
			return inport.array.tracer
		}
	}

	for _, outport := range runtimeIO.Out.ports {
		if outport.single != nil {
			return outport.single.tracer
		}
		if outport.array != nil {
			return outport.array.tracer
		}
	}

	panic("runtime tracer not found in IO ports")
}

type Inports struct {
	ports map[string]Inport
}

func (f Inports) Ports() map[string]Inport {
	return f.ports
}

func (f Inports) Single(name string) (SingleInport, error) {
	ports, ok := f.ports[name]
	if !ok {
		return SingleInport{}, fmt.Errorf("single port not found by name: %v", name)
	}

	if ports.single == nil {
		return SingleInport{}, fmt.Errorf("port found but is not single: %v", name)
	}

	return *ports.single, nil
}

func NewInports(ports map[string]Inport) Inports {
	return Inports{
		ports: ports,
	}
}

type Inport struct {
	array  *ArrayInport
	single *SingleInport
}

func (f Inport) Array() *ArrayInport {
	return f.array
}

func (f Inport) Single() *SingleInport {
	return f.single
}

func NewInport(
	array *ArrayInport,
	single *SingleInport,
) Inport {
	return Inport{
		array:  array,
		single: single,
	}
}

type SingleInport struct {
	tracer      *Tracer
	interceptor Interceptor
	ch          <-chan OrderedMsg
	addr        PortAddr
}

func NewSingleInport(
	tracer *Tracer,
	ch <-chan OrderedMsg,
	addr PortAddr,
	interceptor Interceptor,
) *SingleInport {
	return &SingleInport{tracer: tracer, addr: addr, interceptor: interceptor, ch: ch}
}

// Receive returns the next incoming transport envelope with its runtime ordering metadata.
func (s SingleInport) Receive(ctx context.Context) (OrderedMsg, bool) {
	var ordered OrderedMsg
	select {
	case <-ctx.Done():
		return OrderedMsg{}, false
	case v := <-s.ch:
		ordered = v
	}

	slotAddr := PortSlotAddr{
		Path: s.addr.Path,
		Port: s.addr.Port,
	}
	s.tracer.recordReceived(slotAddr, ordered)
	ordered = s.interceptor.Received(ctx, slotAddr, ordered)
	return ordered, true
}

func (f Inports) Array(name string) (ArrayInport, error) {
	ports, ok := f.ports[name]
	if !ok {
		return ArrayInport{}, fmt.Errorf("array port not found by name: %v", name)
	}

	if ports.array == nil {
		return ArrayInport{}, fmt.Errorf("port found but is not array: %v", name)
	}

	return *ports.array, nil
}

//nolint:recvcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
type ArrayInport struct {
	addr        PortAddr
	tracer      *Tracer
	interceptor Interceptor
	chans       []<-chan OrderedMsg
	buf         []SelectedMsg // Select functionality needs buffer to guarantee correct order.
	// waitCases holds one receive case per slot plus a trailing ctx.Done() case.
	// It is built lazily for waits on more than eight slots.
	waitCases []reflect.SelectCase
	bufIdx    int // Next unread index in buf.
}

func NewArrayInport(
	tracer *Tracer,
	chans []<-chan OrderedMsg,
	addr PortAddr,
	interceptor Interceptor,
) *ArrayInport {
	return &ArrayInport{
		tracer:      tracer,
		addr:        addr,
		interceptor: interceptor,
		chans:       chans,
		buf:         make([]SelectedMsg, 0, len(chans)),
	}
}

// Receive receives a message from a specific array slot together with its runtime ordering metadata.
func (a *ArrayInport) Receive(ctx context.Context, idx int) (OrderedMsg, bool) {
	select {
	case <-ctx.Done():
		return OrderedMsg{}, false
		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	case v := <-a.chans[idx]: //nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		index := Uint8Index(idx)
		slotAddr := PortSlotAddr{
			Path:  a.addr.Path,
			Port:  a.addr.Port,
			Index: &index,
		}
		a.tracer.recordReceived(slotAddr, v)
		ordered := a.interceptor.Received(ctx, slotAddr, v)
		return ordered, true
	}
}

// ReceiveAll receives messages from all available array inport slots just once.
// It returns false if context is done or if the provided function returns false.
// The function is called for each message received.
// The function should return false if it wants to stop receiving messages.
// Functions receive full transport envelopes and are called in order of incoming messages, not in order of slots.
//
//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a *ArrayInport) ReceiveAll(ctx context.Context, f func(idx int, ordered OrderedMsg) bool) bool {
	// IDEA return channel instead of taking function
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	var wg sync.WaitGroup
	resultChan := make(chan bool, len(a.chans))

	for idx := range a.chans {
		wg.Go(func() {
			select {
			case <-ctx.Done():
				resultChan <- false
			case received := <-a.chans[idx]:
				index := Uint8Index(idx)
				slotAddr := PortSlotAddr{
					Path:  a.addr.Path,
					Port:  a.addr.Port,
					Index: &index,
				}
				a.tracer.recordReceived(slotAddr, received)
				ordered := a.interceptor.Received(ctx, slotAddr, received)
				resultChan <- f(idx, ordered)
			}
		})
	}

	go func() {
		wg.Wait()
		close(resultChan)
	}()

	success := true
	for result := range resultChan {
		if !result {
			success = false
		}
	}

	return success
}

// SelectedMsg is a message selected from available messages on all array inport slots.
type SelectedMsg struct {
	OrderedMsg OrderedMsg
	SlotIdx    uint8
}

func (s SelectedMsg) String() string {
	return fmt.Sprint(s.OrderedMsg)
}

// _select refills a.buf with every message currently available on the slots,
// ordered oldest first, and resets a.bufIdx to 0.
// It blocks until at least one message arrives or ctx is done.
func (a *ArrayInport) _select(ctx context.Context) bool {
	buf := a.buf[:0]
	if cap(buf) < len(a.chans) {
		buf = make([]SelectedMsg, 0, len(a.chans))
	}

	for {
		// Drain without blocking. Several passes give a sender that was racing with
		// the previous pass a chance to be collected into the same ordered batch.
		for range a.chans {
			for slotIdx, slotChan := range a.chans {
				select {
				case <-ctx.Done():
					clear(buf)
					a.buf = buf[:0]
					a.bufIdx = 0
					return false
				case orderedMsg := <-slotChan:
					buf = append(buf, a.selected(ctx, slotIdx, orderedMsg))
				default:
				}
			}
		}

		if len(buf) > 0 {
			sortSelectedMsgs(buf)
			a.buf = buf
			a.bufIdx = 0
			return true
		}

		// Nothing is available: park until a slot has a message instead of spinning.
		slotIdx, orderedMsg, ok := a.wait(ctx)
		if !ok {
			a.buf = buf[:0]
			a.bufIdx = 0
			return false
		}
		buf = append(buf, a.selected(ctx, slotIdx, orderedMsg))
	}
}

func sortSelectedMsgs(buf []SelectedMsg) {
	switch len(buf) {
	case 0, 1:
		return
	case 2:
		if buf[1].OrderedMsg.index < buf[0].OrderedMsg.index {
			buf[0], buf[1] = buf[1], buf[0]
		}
	default:
		slices.SortFunc(buf, func(left, right SelectedMsg) int {
			return cmp.Compare(left.OrderedMsg.index, right.OrderedMsg.index)
		})
	}
}

// wait blocks until any slot delivers a message or ctx is done.
// It returns false only when ctx is done, which is how the program shuts down.
func (a *ArrayInport) wait(ctx context.Context) (int, OrderedMsg, bool) {
	// Up to eight slots cover almost all array inports; a native select avoids
	// reflect.Select allocations and overhead.
	switch len(a.chans) {
	case 1:
		return wait1(ctx, a.chans)
	case 2:
		return wait2(ctx, a.chans)
	case 3:
		return wait3(ctx, a.chans)
	case 4:
		return wait4(ctx, a.chans)
	case 5:
		return wait5(ctx, a.chans)
	case 6:
		return wait6(ctx, a.chans)
	case 7:
		return wait7(ctx, a.chans)
	case 8:
		return wait8(ctx, a.chans)
	default:
		return a.waitReflect(ctx)
	}
}

func (a *ArrayInport) waitReflect(ctx context.Context) (int, OrderedMsg, bool) {
	// Case i receives from slot i; the trailing case is ctx.Done().
	doneCaseIdx := len(a.chans)
	if a.waitCases == nil {
		a.waitCases = make([]reflect.SelectCase, doneCaseIdx+1)
		for slotIdx, ch := range a.chans {
			a.waitCases[slotIdx] = reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(ch)}
		}
	}
	// Refresh the done case on every call: ctx belongs to the caller.
	a.waitCases[doneCaseIdx] = reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(ctx.Done())}

	chosen, value, _ := reflect.Select(a.waitCases)
	if chosen == doneCaseIdx {
		return 0, OrderedMsg{}, false
	}
	orderedMsg, ok := reflect.TypeAssert[OrderedMsg](value)
	if !ok {
		// Slots are typed <-chan OrderedMsg, so this is a runtime invariant violation.
		panic(fmt.Sprintf("runtime: array inport %s:%s received %T", a.addr.Path, a.addr.Port, value.Interface()))
	}
	return chosen, orderedMsg, true
}

func wait1(ctx context.Context, chans []<-chan OrderedMsg) (int, OrderedMsg, bool) {
	select {
	case <-ctx.Done():
		return 0, OrderedMsg{}, false
	case orderedMsg := <-chans[0]:
		return 0, orderedMsg, true
	}
}

func wait2(ctx context.Context, chans []<-chan OrderedMsg) (int, OrderedMsg, bool) {
	select {
	case <-ctx.Done():
		return 0, OrderedMsg{}, false
	case orderedMsg := <-chans[0]:
		return 0, orderedMsg, true
	case orderedMsg := <-chans[1]:
		return 1, orderedMsg, true
	}
}

func wait3(ctx context.Context, chans []<-chan OrderedMsg) (int, OrderedMsg, bool) {
	select {
	case <-ctx.Done():
		return 0, OrderedMsg{}, false
	case orderedMsg := <-chans[0]:
		return 0, orderedMsg, true
	case orderedMsg := <-chans[1]:
		return 1, orderedMsg, true
	case orderedMsg := <-chans[2]:
		return 2, orderedMsg, true
	}
}

func wait4(ctx context.Context, chans []<-chan OrderedMsg) (int, OrderedMsg, bool) {
	select {
	case <-ctx.Done():
		return 0, OrderedMsg{}, false
	case orderedMsg := <-chans[0]:
		return 0, orderedMsg, true
	case orderedMsg := <-chans[1]:
		return 1, orderedMsg, true
	case orderedMsg := <-chans[2]:
		return 2, orderedMsg, true
	case orderedMsg := <-chans[3]:
		return 3, orderedMsg, true
	}
}

func wait5(ctx context.Context, chans []<-chan OrderedMsg) (int, OrderedMsg, bool) {
	select {
	case <-ctx.Done():
		return 0, OrderedMsg{}, false
	case orderedMsg := <-chans[0]:
		return 0, orderedMsg, true
	case orderedMsg := <-chans[1]:
		return 1, orderedMsg, true
	case orderedMsg := <-chans[2]:
		return 2, orderedMsg, true
	case orderedMsg := <-chans[3]:
		return 3, orderedMsg, true
	case orderedMsg := <-chans[4]:
		return 4, orderedMsg, true
	}
}

func wait6(ctx context.Context, chans []<-chan OrderedMsg) (int, OrderedMsg, bool) {
	select {
	case <-ctx.Done():
		return 0, OrderedMsg{}, false
	case orderedMsg := <-chans[0]:
		return 0, orderedMsg, true
	case orderedMsg := <-chans[1]:
		return 1, orderedMsg, true
	case orderedMsg := <-chans[2]:
		return 2, orderedMsg, true
	case orderedMsg := <-chans[3]:
		return 3, orderedMsg, true
	case orderedMsg := <-chans[4]:
		return 4, orderedMsg, true
	case orderedMsg := <-chans[5]:
		return 5, orderedMsg, true
	}
}

func wait7(ctx context.Context, chans []<-chan OrderedMsg) (int, OrderedMsg, bool) {
	select {
	case <-ctx.Done():
		return 0, OrderedMsg{}, false
	case orderedMsg := <-chans[0]:
		return 0, orderedMsg, true
	case orderedMsg := <-chans[1]:
		return 1, orderedMsg, true
	case orderedMsg := <-chans[2]:
		return 2, orderedMsg, true
	case orderedMsg := <-chans[3]:
		return 3, orderedMsg, true
	case orderedMsg := <-chans[4]:
		return 4, orderedMsg, true
	case orderedMsg := <-chans[5]:
		return 5, orderedMsg, true
	case orderedMsg := <-chans[6]:
		return 6, orderedMsg, true
	}
}

func wait8(ctx context.Context, chans []<-chan OrderedMsg) (int, OrderedMsg, bool) {
	select {
	case <-ctx.Done():
		return 0, OrderedMsg{}, false
	case orderedMsg := <-chans[0]:
		return 0, orderedMsg, true
	case orderedMsg := <-chans[1]:
		return 1, orderedMsg, true
	case orderedMsg := <-chans[2]:
		return 2, orderedMsg, true
	case orderedMsg := <-chans[3]:
		return 3, orderedMsg, true
	case orderedMsg := <-chans[4]:
		return 4, orderedMsg, true
	case orderedMsg := <-chans[5]:
		return 5, orderedMsg, true
	case orderedMsg := <-chans[6]:
		return 6, orderedMsg, true
	case orderedMsg := <-chans[7]:
		return 7, orderedMsg, true
	}
}

// selected records the receipt of a slot message and wraps it with its slot index.
func (a *ArrayInport) selected(ctx context.Context, slotIdx int, orderedMsg OrderedMsg) SelectedMsg {
	index := Uint8Index(slotIdx)
	slotAddr := PortSlotAddr{
		Path: a.addr.Path, Port: a.addr.Port,
		Index: &index,
	}
	a.tracer.recordReceived(slotAddr, orderedMsg)
	orderedMsg = a.interceptor.Received(ctx, slotAddr, orderedMsg)
	return SelectedMsg{OrderedMsg: orderedMsg, SlotIdx: index}
}

// Select returns oldest available message across all available array inport slots.
func (a *ArrayInport) Select(ctx context.Context) (SelectedMsg, bool) {
	if a.bufIdx >= len(a.buf) {
		if !a._select(ctx) {
			return SelectedMsg{}, false
		}
	}

	selected := a.buf[a.bufIdx]
	a.buf[a.bufIdx] = SelectedMsg{}
	a.bufIdx++
	if a.bufIdx == len(a.buf) {
		a.buf = a.buf[:0]
		a.bufIdx = 0
	}

	return selected, true
}

func (a *ArrayInport) Len() int {
	return len(a.chans)
}

type Outports struct {
	ports map[string]Outport
}

func NewOutports(ports map[string]Outport) Outports {
	return Outports{ports}
}

func (f Outports) Single(name string) (SingleOutport, error) {
	port, ok := f.ports[name]
	if !ok {
		return SingleOutport{}, fmt.Errorf("outport '%v' not found", name)
	}

	if port.single == nil {
		return SingleOutport{}, fmt.Errorf("outport '%v' is not single", name)
	}

	return *port.single, nil
}

func (f Outports) Array(name string) (ArrayOutport, error) {
	port, ok := f.ports[name]
	if !ok {
		return ArrayOutport{}, fmt.Errorf("port '%v' not found", name)
	}

	if port.array == nil {
		return ArrayOutport{}, fmt.Errorf("port '%v' is not array", name)
	}

	return *port.array, nil
}

type Outport struct {
	single *SingleOutport
	array  *ArrayOutport
}

func NewOutport(
	single *SingleOutport,
	array *ArrayOutport,
) Outport {
	return Outport{single, array}
}

type SingleOutport struct {
	tracer      *Tracer
	interceptor Interceptor
	ch          chan<- OrderedMsg
	addr        PortAddr // TODO Meta{PortAddr, IntermediateConnections}
}

func NewSingleOutport(
	tracer *Tracer,
	addr PortAddr,
	interceptor Interceptor,
	outCh chan<- OrderedMsg,
) *SingleOutport {
	return &SingleOutport{
		tracer:      tracer,
		addr:        addr,
		interceptor: interceptor,
		ch:          outCh,
	}
}

func (s SingleOutport) Send(ctx context.Context, msg messages.Msg, causes ...OrderedMsg) bool {
	ordered, causes := newOrderedMsg(msg, causes)
	slotAddr := PortSlotAddr{
		Path: s.addr.Path,
		Port: s.addr.Port,
	}
	select {
	case <-ctx.Done():
		return false
	case s.ch <- ordered:
		hop := s.tracer.recordSent(slotAddr, ordered, causes)
		s.interceptor.Sent(ctx, slotAddr, ordered, hop)
		return true
	}
}

type Interceptor interface {
	Sent(context.Context, PortSlotAddr, OrderedMsg, TraceHop)
	Received(context.Context, PortSlotAddr, OrderedMsg) OrderedMsg
}

type PortSlotAddr struct {
	Index *uint8 `json:",omitempty"` // nil means single port
	PortAddr
}

type ArrayOutport struct {
	tracer      *Tracer
	interceptor Interceptor
	addr        PortAddr
	slots       []chan<- OrderedMsg
}

func NewArrayOutport(tracer *Tracer, addr PortAddr, interceptor Interceptor, slots []chan<- OrderedMsg) *ArrayOutport {
	return &ArrayOutport{tracer: tracer, interceptor: interceptor, addr: addr, slots: slots}
}

func (a *ArrayOutport) Send(ctx context.Context, idx uint8, msg messages.Msg, causes ...OrderedMsg) bool {
	ordered, causes := newOrderedMsg(msg, causes)
	slotAddr := PortSlotAddr{
		Path:  a.addr.Path,
		Port:  a.addr.Port,
		Index: &idx,
	}
	select {
	case <-ctx.Done():
		return false
	case a.slots[idx] <- ordered:
		hop := a.tracer.recordSent(slotAddr, ordered, causes)
		a.interceptor.Sent(ctx, slotAddr, ordered, hop)
		return true
	}
}

// SendAll sends the same message to each slot independently. It waits for all
// workers and returns false if cancellation prevented any slot from sending.
func (a *ArrayOutport) SendAll(ctx context.Context, msg messages.Msg, causes ...OrderedMsg) bool {
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	var wg sync.WaitGroup
	var canceled atomic.Bool

	for idx := range a.slots {
		wg.Go(func() {
			ordered, causes := newOrderedMsg(msg, causes)
			i := Uint8Index(idx)
			slotAddr := PortSlotAddr{
				PortAddr: a.addr,
				Index:    &i,
			}
			select {
			case <-ctx.Done():
				canceled.Store(true)
			case a.slots[idx] <- ordered:
				hop := a.tracer.recordSent(slotAddr, ordered, causes)
				a.interceptor.Sent(ctx, slotAddr, ordered, hop)
			}
		})
	}

	wg.Wait()
	return !canceled.Load()
}

func newOrderedMsg(msg messages.Msg, causes []OrderedMsg) (OrderedMsg, []OrderedMsg) {
	index := counter.Add(1)
	ordered, ok := msg.(OrderedMsg)
	if !ok {
		return OrderedMsg{Msg: msg, index: index}, causes
	}
	if len(causes) == 0 {
		causes = []OrderedMsg{ordered}
	}
	return OrderedMsg{Msg: ordered.Msg, index: index}, causes
}

func (a *ArrayOutport) Len() int {
	return len(a.slots)
}

type PortAddr struct {
	Path string `json:"Path"`
	Port string `json:"Port"`
}
