package runtime

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
)

type wiringPortKey struct {
	path    string
	port    string
	index   uint8
	indexed bool
}

func (key wiringPortKey) String() string {
	if key.indexed {
		return key.path + ":" + key.port + "[" + strconv.Itoa(int(key.index)) + "]"
	}
	return key.path + ":" + key.port
}

type wiringEndpoint struct {
	funcRef string
	addr    wiringPortKey
}

func (endpoint wiringEndpoint) String() string {
	return endpoint.addr.String() + " (" + endpoint.funcRef + ")"
}

type wiringCollector struct {
	senders       map[uintptr][]wiringEndpoint
	receivers     map[uintptr][]wiringEndpoint
	senderAddrs   map[wiringPortKey][]wiringEndpoint
	receiverAddrs map[wiringPortKey][]wiringEndpoint
	violations    []string
}

func newWiringCollector() *wiringCollector {
	return &wiringCollector{
		senders:       map[uintptr][]wiringEndpoint{},
		receivers:     map[uintptr][]wiringEndpoint{},
		senderAddrs:   map[wiringPortKey][]wiringEndpoint{},
		receiverAddrs: map[wiringPortKey][]wiringEndpoint{},
	}
}

// DebugValidation verifies that the program graph has strict 1-to-1 channel
// wiring with no nil channels, no unconnected endpoints, and no duplicate port
// addresses. It is intended for language developers debugging compiler output
// and panics with diagnostics if any invariant is violated.
func DebugValidation(prog Program) {
	violations := validateGraphWiring(prog)
	if len(violations) == 0 {
		return
	}

	var builder strings.Builder
	builder.WriteString("graph wiring validation failed (")
	builder.WriteString(strconv.Itoa(len(violations)))
	builder.WriteString(" violation(s)):\n")
	for _, violation := range violations {
		builder.WriteString("  - ")
		builder.WriteString(violation)
		builder.WriteByte('\n')
	}
	panic(builder.String())
}

func validateGraphWiring(prog Program) []string {
	collector := newWiringCollector()
	collector.collectProgramBoundary(prog)
	for _, call := range prog.FuncCalls {
		collector.collectFuncCall(call)
	}

	collector.checkDuplicateAddrs("sender", collector.senderAddrs)
	collector.checkDuplicateAddrs("receiver", collector.receiverAddrs)
	collector.checkChannelMultiplicity("sender", collector.senders)
	collector.checkChannelMultiplicity("receiver", collector.receivers)
	collector.checkConnections()

	slices.Sort(collector.violations)
	return collector.violations
}

func (collector *wiringCollector) collectProgramBoundary(prog Program) {
	if prog.Start == nil {
		collector.violations = append(collector.violations, "nil prog.Start outport")
	} else {
		addr := singlePortAddr(prog.Start.addr)
		if addr == (PortAddr{}) {
			addr = PortAddr{Path: "prog", Port: "Start"}
		}
		collector.recordSender(prog.Start.ch, wiringEndpoint{
			funcRef: "Program",
			addr:    wiringPortKey{path: addr.Path, port: addr.Port},
		})
	}

	if prog.Stop == nil {
		collector.violations = append(collector.violations, "nil prog.Stop inport")
	} else {
		addr := singlePortAddr(prog.Stop.addr)
		if addr == (PortAddr{}) {
			addr = PortAddr{Path: "prog", Port: "Stop"}
		}
		collector.recordReceiver(prog.Stop.ch, wiringEndpoint{
			funcRef: "Program",
			addr:    wiringPortKey{path: addr.Path, port: addr.Port},
		})
	}
}

func (collector *wiringCollector) collectFuncCall(call FuncCall) {
	for portName, inport := range call.IO.In.ports {
		collector.collectInport(call.Ref, portName, inport)
	}
	for portName, outport := range call.IO.Out.ports {
		collector.collectOutport(call.Ref, portName, outport)
	}
}

func (collector *wiringCollector) collectInport(funcRef, portName string, inport Inport) {
	switch {
	case inport.single != nil && inport.array != nil:
		collector.recordMalformedPort("inport", funcRef, portName, "has both single and array ports set")
	case inport.single != nil:
		collector.recordReceiver(inport.single.ch, singleEndpoint(funcRef, singlePortAddr(inport.single.addr)))
	case inport.array != nil:
		recordArrayChans(inport.array.chans, inport.array.slotAddrs, funcRef, collector.recordReceiver)
	default:
		collector.recordMalformedPort("inport", funcRef, portName, "is empty")
	}
}

func (collector *wiringCollector) collectOutport(funcRef, portName string, outport Outport) {
	switch {
	case outport.single != nil && outport.array != nil:
		collector.recordMalformedPort("outport", funcRef, portName, "has both single and array ports set")
	case outport.single != nil:
		collector.recordSender(outport.single.ch, singleEndpoint(funcRef, singlePortAddr(outport.single.addr)))
	case outport.array != nil:
		recordArrayChans(outport.array.chans, outport.array.slotAddrs, funcRef, collector.recordSender)
	default:
		collector.recordMalformedPort("outport", funcRef, portName, "is empty")
	}
}

func (collector *wiringCollector) recordMalformedPort(kind, funcRef, portName, reason string) {
	collector.violations = append(
		collector.violations,
		kind+" "+portName+" ("+funcRef+") "+reason,
	)
}

func singlePortAddr(slot *PortSlotAddr) PortAddr {
	if slot == nil {
		return PortAddr{}
	}
	return slot.PortAddr
}

func singleEndpoint(funcRef string, addr PortAddr) wiringEndpoint {
	return wiringEndpoint{
		funcRef: funcRef,
		addr:    wiringPortKey{path: addr.Path, port: addr.Port},
	}
}

func recordArrayChans[T any](chans []T, slotAddrs []PortSlotAddr, funcRef string, record func(T, wiringEndpoint)) {
	for idx, channel := range chans {
		var key wiringPortKey
		if idx < len(slotAddrs) {
			slot := slotAddrs[idx]
			key = wiringPortKey{
				path:    slot.Path,
				port:    slot.Port,
				index:   Uint8Index(idx),
				indexed: true,
			}
			if slot.Index != nil {
				key.index = *slot.Index
			}
		} else {
			key = wiringPortKey{
				index:   Uint8Index(idx),
				indexed: true,
			}
		}
		record(channel, wiringEndpoint{
			funcRef: funcRef,
			addr:    key,
		})
	}
}

func (collector *wiringCollector) recordSender(channel chan<- OrderedMsg, endpoint wiringEndpoint) {
	collector.senderAddrs[endpoint.addr] = append(collector.senderAddrs[endpoint.addr], endpoint)
	if channel == nil {
		collector.violations = append(collector.violations, "nil sender channel at "+endpoint.String())
		return
	}
	chPtr := reflect.ValueOf(channel).Pointer()
	collector.senders[chPtr] = append(collector.senders[chPtr], endpoint)
}

func (collector *wiringCollector) recordReceiver(channel <-chan OrderedMsg, endpoint wiringEndpoint) {
	collector.receiverAddrs[endpoint.addr] = append(collector.receiverAddrs[endpoint.addr], endpoint)
	if channel == nil {
		collector.violations = append(collector.violations, "nil receiver channel at "+endpoint.String())
		return
	}
	chPtr := reflect.ValueOf(channel).Pointer()
	collector.receivers[chPtr] = append(collector.receivers[chPtr], endpoint)
}

func (collector *wiringCollector) checkDuplicateAddrs(role string, addrs map[wiringPortKey][]wiringEndpoint) {
	for key, endpoints := range addrs {
		if len(endpoints) > 1 {
			collector.violations = append(
				collector.violations,
				"duplicate "+role+" port address "+key.String()+": "+formatWiringEndpoints(endpoints),
			)
		}
	}
}

func (collector *wiringCollector) checkChannelMultiplicity(role string, channels map[uintptr][]wiringEndpoint) {
	for chPtr, endpoints := range channels {
		if len(endpoints) > 1 {
			collector.violations = append(
				collector.violations,
				"duplicate "+role+"s on channel "+formatChannelPtr(chPtr)+": "+formatWiringEndpoints(endpoints),
			)
		}
	}
}

func (collector *wiringCollector) checkConnections() {
	for chPtr, endpoints := range collector.senders {
		if _, ok := collector.receivers[chPtr]; !ok {
			collector.violations = append(
				collector.violations,
				"unconnected sender on channel "+formatChannelPtr(chPtr)+": "+formatWiringEndpoints(endpoints)+" -> ???",
			)
		}
	}
	for chPtr, endpoints := range collector.receivers {
		if _, ok := collector.senders[chPtr]; !ok {
			collector.violations = append(
				collector.violations,
				"unconnected receiver on channel "+formatChannelPtr(chPtr)+": ??? -> "+formatWiringEndpoints(endpoints),
			)
		}
	}
}

func formatChannelPtr(chPtr uintptr) string {
	return "0x" + strconv.FormatUint(uint64(chPtr), 16)
}

func formatWiringEndpoints(endpoints []wiringEndpoint) string {
	formatted := make([]string, len(endpoints))
	for idx, endpoint := range endpoints {
		formatted[idx] = endpoint.String()
	}
	slices.Sort(formatted)
	return strings.Join(formatted, ", ")
}
