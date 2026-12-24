package funcs

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// --- Errors ---

func errFromErr(err error) messages.StructMsg {
	return errFromString(err.Error())
}

func errFromString(s string) messages.StructMsg {
	return messages.NewStructMsg([]messages.StructField{
		messages.NewStructField("text", messages.NewStringMsg(s)),
		messages.NewStructField("child", messages.NewUnionMsg("None", nil)),
	})
}

// --- Structs ---

func emptyStruct() messages.StructMsg {
	return messages.NewStructMsg(nil)
}

// --- Receives ---

func receive2(
	ctx context.Context,
	firstIn runtime.SingleInport,
	secondIn runtime.SingleInport,
) (runtime.OrderedMsg, runtime.OrderedMsg, bool) {
	var firstMsg, secondMsg runtime.OrderedMsg
	var firstOK, secondOK bool

	var waitGroup sync.WaitGroup
	waitGroup.Go(func() {
		firstMsg, firstOK = firstIn.Receive(ctx)
	})
	waitGroup.Go(func() {
		secondMsg, secondOK = secondIn.Receive(ctx)
	})
	waitGroup.Wait()

	return firstMsg, secondMsg, firstOK && secondOK
}

func receive3(
	ctx context.Context,
	firstIn runtime.SingleInport,
	secondIn runtime.SingleInport,
	thirdIn runtime.SingleInport,
) (runtime.OrderedMsg, runtime.OrderedMsg, runtime.OrderedMsg, bool) {
	var firstMsg, secondMsg, thirdMsg runtime.OrderedMsg
	var firstOK, secondOK, thirdOK bool

	var waitGroup sync.WaitGroup
	waitGroup.Go(func() {
		firstMsg, firstOK = firstIn.Receive(ctx)
	})
	waitGroup.Go(func() {
		secondMsg, secondOK = secondIn.Receive(ctx)
	})
	waitGroup.Go(func() {
		thirdMsg, thirdOK = thirdIn.Receive(ctx)
	})
	waitGroup.Wait()

	return firstMsg, secondMsg, thirdMsg, firstOK && secondOK && thirdOK
}

func receive4(
	ctx context.Context,
	firstIn runtime.SingleInport,
	secondIn runtime.SingleInport,
	thirdIn runtime.SingleInport,
	fourthIn runtime.SingleInport,
) (runtime.OrderedMsg, runtime.OrderedMsg, runtime.OrderedMsg, runtime.OrderedMsg, bool) {
	var firstMsg, secondMsg, thirdMsg, fourthMsg runtime.OrderedMsg
	var firstOK, secondOK, thirdOK, fourthOK bool

	var waitGroup sync.WaitGroup
	waitGroup.Go(func() {
		firstMsg, firstOK = firstIn.Receive(ctx)
	})
	waitGroup.Go(func() {
		secondMsg, secondOK = secondIn.Receive(ctx)
	})
	waitGroup.Go(func() {
		thirdMsg, thirdOK = thirdIn.Receive(ctx)
	})
	waitGroup.Go(func() {
		fourthMsg, fourthOK = fourthIn.Receive(ctx)
	})
	waitGroup.Wait()

	return firstMsg, secondMsg, thirdMsg, fourthMsg, firstOK && secondOK && thirdOK && fourthOK
}

// --- Timers ---

// sleep waits for d and reports true, or returns false as soon as ctx is
// cancelled, so a stopping program does not wait for a pending timer.
func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		timer.Stop()
		return false
	}
}

// --- Message utils ---

// Runtime style note: keep OrderedMsg access explicit (selected.OrderedMsg.Msg),
// do not rely on promoted fields from embedded structs in hot paths.
//
// tryToUnboxIfUnion returns union payload if message is a data-carrying union;
// otherwise it returns the original message unchanged.
//
//nolint:ireturn // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func tryToUnboxIfUnion(msg messages.Msg) messages.Msg {
	unionMsg, ok := messages.AsUnion(msg)
	if !ok {
		return msg
	}

	if unionMsg.Data() == nil {
		return msg
	}

	return unionMsg.Data()
}

// --- Trace ---

// formatTerminationDataflowTrace renders termination-oriented dataflow ancestry
// for the current message. Missing trace data is treated as invariant violation.
func formatTerminationDataflowTrace(title string, msg runtime.OrderedMsg) string {
	tree, ok := traceFromOrderedMsg(msg)
	if !ok {
		panic("runtime invariant: missing dataflow trace for termination message")
	}

	var builder strings.Builder
	receiver := "<?>"
	if tree.Hop.Receiver != nil {
		receiver = formatTracePortSlotAddr(*tree.Hop.Receiver)
	}
	component := traceComponentName(tree.Hop.Receiver)
	stats := collectTraceRenderStats(&tree)

	builder.WriteString(title + "\n")
	builder.WriteString("direction: newest <- oldest (top -> bottom)\n")
	builder.WriteString("sink: " + receiver + "\n")
	if component != "" {
		builder.WriteString("component: " + component + "\n")
	}
	builder.WriteString(formatTraceHopFlow(tree.Hop, stats, true) + "\n")
	for i := range tree.Parents {
		formatTraceTree(&builder, &tree.Parents[i], "", i == len(tree.Parents)-1, stats)
	}

	return strings.TrimRight(builder.String(), "\n")
}

func writeTerminationTrace(title string, msg runtime.OrderedMsg) {
	trace := formatTerminationDataflowTrace(title, msg)
	if _, err := fmt.Fprintln(os.Stderr, trace); err != nil {
		panic(err)
	}
}

// traceTree is a derived, read-only projection of the hops a message carries.
// It is intentionally denormalized for traversal/formatting APIs.
type traceTree struct {
	Hop     traceHop
	Parents []traceTree
	// Omitted marks a hop whose older causes are beyond runtime.TraceDepth.
	Omitted bool
}

// traceHop is the sender and receiver of one hop as the printer shows them;
// nil means unknown.
type traceHop struct {
	Sender   *runtime.PortSlotAddr
	Receiver *runtime.PortSlotAddr
}

type traceRenderStats struct {
	senderPortsByPath   map[string]map[string]struct{}
	receiverPortsByPath map[string]map[string]struct{}
}

func collectTraceRenderStats(tree *traceTree) traceRenderStats {
	stats := traceRenderStats{
		senderPortsByPath:   map[string]map[string]struct{}{},
		receiverPortsByPath: map[string]map[string]struct{}{},
	}

	var visit func(*traceTree)
	visit = func(node *traceTree) {
		if node.Hop.Sender != nil {
			addPort(stats.senderPortsByPath, normalizeTracePortPath(node.Hop.Sender.Path), node.Hop.Sender.Port)
		}
		if node.Hop.Receiver != nil {
			addPort(stats.receiverPortsByPath, normalizeTracePortPath(node.Hop.Receiver.Path), node.Hop.Receiver.Port)
		}
		for i := range node.Parents {
			visit(&node.Parents[i])
		}
	}
	visit(tree)

	return stats
}

func addPort(portsByPath map[string]map[string]struct{}, path, port string) {
	ports, ok := portsByPath[path]
	if !ok {
		ports = map[string]struct{}{}
		portsByPath[path] = ports
	}
	ports[port] = struct{}{}
}

func formatTraceTree(
	builder *strings.Builder,
	tree *traceTree,
	prefix string,
	isLast bool,
	stats traceRenderStats,
) {
	connector := "├─ "
	nextPrefix := prefix + "│  "
	if isLast {
		connector = "└─ "
		nextPrefix = prefix + "   "
	}
	builder.WriteString(prefix + connector + formatTraceHopFlow(tree.Hop, stats, false) + "\n")
	for i := range tree.Parents {
		formatTraceTree(builder, &tree.Parents[i], nextPrefix, i == len(tree.Parents)-1, stats)
	}
	if tree.Omitted {
		builder.WriteString(nextPrefix + "└─ " + omittedTraceHops + "\n")
	}
}

// omittedTraceHops replaces the causes cut at runtime.TraceDepth.
const omittedTraceHops = "... older hops omitted"

func formatTraceHopFlow(hop traceHop, stats traceRenderStats, forceReceiverPort bool) string {
	recv := "<?>"
	send := "<?>"
	if hop.Receiver != nil {
		recv = formatTraceEndpoint(*hop.Receiver, false, stats, forceReceiverPort)
	}
	if hop.Sender != nil {
		send = formatTraceEndpoint(*hop.Sender, true, stats, false)
	}
	return fmt.Sprintf("%s <- %s", recv, send)
}

func traceComponentName(receiver *runtime.PortSlotAddr) string {
	if receiver == nil {
		return ""
	}

	path := receiver.Path
	path = strings.TrimSuffix(path, "/in")
	path = strings.TrimSuffix(path, "/out")
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

func formatTracePortSlotAddr(slot runtime.PortSlotAddr) string {
	slot.Path = normalizeTracePortPath(slot.Path)
	s := fmt.Sprintf("%s:%s", slot.Path, slot.Port)
	if slot.Index != nil {
		s = fmt.Sprintf("%s[%d]", s, *slot.Index)
	}
	return s
}

func normalizeTracePortPath(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return path
	}

	lastPart := parts[len(parts)-1]
	if lastPart == "in" || lastPart == "out" {
		parts = parts[:len(parts)-1]
	}

	return strings.Join(parts, "/")
}

func formatTraceEndpoint(
	slot runtime.PortSlotAddr,
	isSender bool,
	stats traceRenderStats,
	forcePort bool,
) string {
	path := normalizeTracePortPath(slot.Path)
	if path == "" && slot.Port == "start" {
		return ":start"
	}

	includePort := forcePort || slot.Index != nil || shouldIncludePort(path, slot.Port, isSender, stats)
	formatted := path
	if includePort {
		formatted = fmt.Sprintf("%s:%s", path, slot.Port)
	}
	if slot.Index != nil {
		formatted = fmt.Sprintf("%s[%d]", formatted, *slot.Index)
	}
	return formatted
}

func shouldIncludePort(path, port string, isSender bool, stats traceRenderStats) bool {
	// Keep sink and panic port explicit for readability in termination traces.
	if path == "panic" || port == "data" {
		return true
	}
	portsByPath := stats.receiverPortsByPath
	if isSender {
		portsByPath = stats.senderPortsByPath
	}
	ports := portsByPath[path]
	return len(ports) > 1
}

// traceFromOrderedMsg builds the printable tree of the hops ordered carries,
// at most runtime.TraceDepth levels deep.
func traceFromOrderedMsg(ordered runtime.OrderedMsg) (traceTree, bool) {
	hop := ordered.TraceHop()
	if hop == nil {
		return traceTree{}, false
	}
	return traceTreeFromHop(hop, 1), true
}

// traceTreeFromHop is just a recursive helper for traceFromOrderedMsg;
// level counts hops from the traced message, starting at 1.
func traceTreeFromHop(hop *runtime.TraceHop, level int) traceTree {
	sender := hop.Sender()
	tree := traceTree{Hop: traceHop{Sender: &sender}}
	if receiver, ok := hop.Receiver(); ok {
		tree.Hop.Receiver = &receiver
	}

	causes := hop.Causes()
	if level >= runtime.TraceDepth {
		tree.Omitted = hop.Truncated() || len(causes) > 0
		return tree
	}
	tree.Parents = make([]traceTree, 0, len(causes))
	for _, cause := range causes {
		tree.Parents = append(tree.Parents, traceTreeFromHop(cause, level+1))
	}
	return tree
}
