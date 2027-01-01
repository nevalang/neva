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
	interceptor Interceptor
	ch          <-chan OrderedMsg
	// addr is built once so trace hops can share it instead of copying per message.
	addr *PortSlotAddr
}

func NewSingleInport(
	ch <-chan OrderedMsg,
	addr PortAddr,
	interceptor Interceptor,
) *SingleInport {
	return &SingleInport{addr: &PortSlotAddr{PortAddr: addr}, interceptor: interceptor, ch: ch}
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

	recordReceived(s.addr, ordered)
	ordered = s.interceptor.Received(ctx, *s.addr, ordered)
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
	interceptor Interceptor
	chans       []<-chan OrderedMsg
	// slotAddrs holds one address per slot, built once for trace hops to share.
	// Kept as a parallel slice to chans instead of []PortSlot so wait1..wait8 take
	// []<-chan OrderedMsg directly and _select scans packed 8-byte channel values
	// with zero allocations per run.
	slotAddrs []PortSlotAddr
	buf       []SelectedMsg // Select functionality needs buffer to guarantee correct order.
	// waitCases holds one receive case per slot plus a trailing ctx.Done() case.
	// It is built lazily for waits on more than eight slots.
	waitCases []reflect.SelectCase
	bufIdx    int // Next unread index in buf.
}

func NewArrayInport(
	chans []<-chan OrderedMsg,
	addr PortAddr,
	interceptor Interceptor,
) *ArrayInport {
	return &ArrayInport{
		addr:        addr,
		interceptor: interceptor,
		chans:       chans,
		slotAddrs:   newPortSlotAddrs(addr, len(chans)),
		buf:         make([]SelectedMsg, 0, len(chans)),
	}
}

// newPortSlotAddrs builds the address of every slot of an array port.
func newPortSlotAddrs(addr PortAddr, count int) []PortSlotAddr {
	slots := make([]PortSlotAddr, count)
	for idx := range slots {
		index := Uint8Index(idx)
		slots[idx] = PortSlotAddr{PortAddr: addr, Index: &index}
	}
	return slots
}

// Receive receives a message from a specific array slot together with its runtime ordering metadata.
func (a *ArrayInport) Receive(ctx context.Context, idx int) (OrderedMsg, bool) {
	select {
	case <-ctx.Done():
		return OrderedMsg{}, false
		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	case v := <-a.chans[idx]: //nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		recordReceived(&a.slotAddrs[idx], v)
		ordered := a.interceptor.Received(ctx, a.slotAddrs[idx], v)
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
				recordReceived(&a.slotAddrs[idx], received)
				ordered := a.interceptor.Received(ctx, a.slotAddrs[idx], received)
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
	recordReceived(&a.slotAddrs[slotIdx], orderedMsg)
	orderedMsg = a.interceptor.Received(ctx, a.slotAddrs[slotIdx], orderedMsg)
	return SelectedMsg{OrderedMsg: orderedMsg, SlotIdx: Uint8Index(slotIdx)}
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
	interceptor Interceptor
	// expectedType is nil unless EnablePortTypeValidation attaches it
	// (NEVADEBUG=port_types=1), keeping normal Send paths allocation- and check-free.
	expectedType *messages.ReflectType
	ch           chan<- OrderedMsg
	// addr is built once so trace hops can share it instead of copying per message.
	addr *PortSlotAddr
}

func NewSingleOutport(
	addr PortAddr,
	interceptor Interceptor,
	outCh chan<- OrderedMsg,
) *SingleOutport {
	return &SingleOutport{
		addr:        &PortSlotAddr{PortAddr: addr},
		interceptor: interceptor,
		ch:          outCh,
	}
}

func (s SingleOutport) Send(ctx context.Context, msg messages.Msg, causes ...OrderedMsg) bool {
	ordered := newOrderedMsg(s.addr, msg, causes)
	if s.expectedType != nil {
		validateOutportMsg(*s.addr, ordered.Msg, *s.expectedType)
	}
	select {
	case <-ctx.Done():
		return false
	case s.ch <- ordered:
		s.interceptor.Sent(ctx, *s.addr, ordered)
		return true
	}
}

type Interceptor interface {
	Sent(context.Context, PortSlotAddr, OrderedMsg)
	Received(context.Context, PortSlotAddr, OrderedMsg) OrderedMsg
}

type PortSlotAddr struct {
	Index *uint8 `json:",omitempty"` // nil means single port
	PortAddr
}

type ArrayOutport struct {
	interceptor Interceptor
	// expectedType is nil unless EnablePortTypeValidation attaches it
	// (NEVADEBUG=port_types=1), keeping normal Send paths allocation- and check-free.
	expectedType *messages.ReflectType
	chans        []chan<- OrderedMsg
	// slotAddrs holds one address per slot, built once for trace hops to share.
	// Kept as a parallel slice to chans instead of []PortSlot, matching
	// ArrayInport where chans is passed directly to wait1..wait8 and scanned as
	// packed 8-byte channel values in _select with zero allocations per run.
	slotAddrs []PortSlotAddr
}

func NewArrayOutport(addr PortAddr, interceptor Interceptor, chans []chan<- OrderedMsg) *ArrayOutport {
	return &ArrayOutport{interceptor: interceptor, chans: chans, slotAddrs: newPortSlotAddrs(addr, len(chans))}
}

func (a *ArrayOutport) Send(ctx context.Context, idx uint8, msg messages.Msg, causes ...OrderedMsg) bool {
	ordered := newOrderedMsg(&a.slotAddrs[idx], msg, causes)
	if a.expectedType != nil {
		validateOutportMsg(a.slotAddrs[idx], ordered.Msg, *a.expectedType)
	}
	select {
	case <-ctx.Done():
		return false
	case a.chans[idx] <- ordered:
		a.interceptor.Sent(ctx, a.slotAddrs[idx], ordered)
		return true
	}
}

// SendAll sends the same message to each slot independently. It waits for all
// workers and returns false if cancellation prevented any slot from sending.
func (a *ArrayOutport) SendAll(ctx context.Context, msg messages.Msg, causes ...OrderedMsg) bool {
	if a.expectedType != nil {
		// All slots of an array port share one declared type; unwrap OrderedMsg
		// once before fanning out so every slot does not re-validate the same value.
		rawMsg := msg
		if ordered, ok := msg.(OrderedMsg); ok {
			rawMsg = ordered.Msg
		}
		validateOutportMsg(PortSlotAddr{PortAddr: arrayPortAddr(a.slotAddrs)}, rawMsg, *a.expectedType)
	}
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	var wg sync.WaitGroup
	var canceled atomic.Bool

	for idx := range a.chans {
		wg.Go(func() {
			ordered := newOrderedMsg(&a.slotAddrs[idx], msg, causes)
			select {
			case <-ctx.Done():
				canceled.Store(true)
			case a.chans[idx] <- ordered:
				a.interceptor.Sent(ctx, a.slotAddrs[idx], ordered)
			}
		})
	}

	wg.Wait()
	return !canceled.Load()
}

// newOrderedMsg wraps msg for sending from sender with a new ordering index
// and trace hop. Forwarding a received OrderedMsg without explicit causes
// makes that message the cause.
func newOrderedMsg(sender *PortSlotAddr, msg messages.Msg, causes []OrderedMsg) OrderedMsg {
	index := counter.Add(1)
	if ordered, ok := msg.(OrderedMsg); ok {
		msg = ordered.Msg
		if len(causes) == 0 {
			causes = []OrderedMsg{ordered}
		}
	}
	return OrderedMsg{Msg: msg, hop: newTraceHop(index, sender, causes), index: index}
}

// recordReceived stores the receiving port in the trace hop of ordered.
func recordReceived(receiver *PortSlotAddr, ordered OrderedMsg) {
	if ordered.hop != nil {
		ordered.hop.received(receiver)
	}
}

func (a *ArrayOutport) Len() int {
	return len(a.chans)
}

type PortAddr struct {
	Path string `json:"Path"`
	Port string `json:"Port"`
}

func singlePortAddr(slot *PortSlotAddr) PortAddr {
	if slot == nil {
		return PortAddr{}
	}
	return slot.PortAddr
}

func arrayPortAddr(slotAddrs []PortSlotAddr) PortAddr {
	if len(slotAddrs) == 0 {
		return PortAddr{}
	}
	return slotAddrs[0].PortAddr
}
