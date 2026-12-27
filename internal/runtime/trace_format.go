package runtime

import (
	"fmt"
	"strings"
)

// omittedTraceHops replaces causes cut at TraceDepth when rendering a trace.
const omittedTraceHops = "... older hops omitted"

// FormatTerminationTrace renders termination-oriented dataflow ancestry for
// msg directly from the TraceHop graph it carries (at most TraceDepth levels).
// It runs only on the cold termination/panic path, never during normal message
// passing. Missing trace data is treated as a runtime invariant violation.
func FormatTerminationTrace(title string, msg OrderedMsg) string {
	hop := msg.TraceHop()
	if hop == nil {
		panic("runtime invariant: missing dataflow trace for termination message")
	}

	var builder strings.Builder
	receiver := "<?>"
	receiverAddr := hop.receiver.Load()
	if receiverAddr != nil {
		receiver = formatTracePortSlotAddr(*receiverAddr)
	}
	component := traceComponentName(receiverAddr)
	stats := collectTraceRenderStats(hop)

	builder.WriteString(title + "\n")
	builder.WriteString("direction: newest <- oldest (top -> bottom)\n")
	builder.WriteString("sink: " + receiver + "\n")
	if component != "" {
		builder.WriteString("component: " + component + "\n")
	}
	builder.WriteString(formatTraceHopFlow(hop, stats, true) + "\n")
	formatTraceCauses(&builder, hop, 1, "", stats)

	return strings.TrimRight(builder.String(), "\n")
}

type traceRenderStats struct {
	senderPortsByPath   map[string]map[string]struct{}
	receiverPortsByPath map[string]map[string]struct{}
}

func collectTraceRenderStats(root *TraceHop) traceRenderStats {
	stats := traceRenderStats{
		senderPortsByPath:   map[string]map[string]struct{}{},
		receiverPortsByPath: map[string]map[string]struct{}{},
	}

	var visit func(*TraceHop, int)
	visit = func(hop *TraceHop, level int) {
		if hop.sender != nil {
			addPort(stats.senderPortsByPath, normalizeTracePortPath(hop.sender.Path), hop.sender.Port)
		}
		if receiver := hop.receiver.Load(); receiver != nil {
			addPort(stats.receiverPortsByPath, normalizeTracePortPath(receiver.Path), receiver.Port)
		}
		if level >= TraceDepth {
			return
		}
		for _, cause := range hop.causes {
			visit(cause, level+1)
		}
	}
	visit(root, 1)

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
	hop *TraceHop,
	level int,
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
	builder.WriteString(prefix + connector + formatTraceHopFlow(hop, stats, false) + "\n")
	formatTraceCauses(builder, hop, level, nextPrefix, stats)
}

func formatTraceCauses(
	builder *strings.Builder,
	hop *TraceHop,
	level int,
	prefix string,
	stats traceRenderStats,
) {
	// A hop's history is cut off either because capDepth already dropped its
	// older causes (hop.truncated) or because printing reached TraceDepth while
	// deeper causes are still attached in memory (up to 2*TraceDepth).
	if level >= TraceDepth {
		if hop.truncated || len(hop.causes) > 0 {
			builder.WriteString(prefix + "└─ " + omittedTraceHops + "\n")
		}
		return
	}
	for i, cause := range hop.causes {
		formatTraceTree(builder, cause, level+1, prefix, i == len(hop.causes)-1, stats)
	}
	if len(hop.causes) == 0 && hop.truncated {
		builder.WriteString(prefix + "└─ " + omittedTraceHops + "\n")
	}
}

func formatTraceHopFlow(hop *TraceHop, stats traceRenderStats, forceReceiverPort bool) string {
	recv := "<?>"
	send := "<?>"
	if receiver := hop.receiver.Load(); receiver != nil {
		recv = formatTraceEndpoint(*receiver, false, stats, forceReceiverPort)
	}
	if hop.sender != nil {
		send = formatTraceEndpoint(*hop.sender, true, stats, false)
	}
	return fmt.Sprintf("%s <- %s", recv, send)
}

func traceComponentName(receiver *PortSlotAddr) string {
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

func formatTracePortSlotAddr(slot PortSlotAddr) string {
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
	slot PortSlotAddr,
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
