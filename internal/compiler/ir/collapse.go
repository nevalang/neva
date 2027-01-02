package ir

const maxArrayPortSlots = 256 // PortAddr.Idx is uint8 (0..255)

// CollapseTrivialNodes simplifies an already graph-reduced IR program by:
//   - pruning fan_out branches that feed directly into del (converting a
//     zero-output fan_out into del, and dropping unreferenced del nodes),
//   - flattening nested fan_out -> fan_out chains into a single fan_out
//     (within the 256-slot uint8 array port limit),
//   - flattening nested fan_in -> fan_in chains into a single fan_in
//     (within the 256-slot uint8 array port limit), and
//   - bypassing trivial single-slot fan_out and fan_in nodes.
//
// Callers must run GraphReduction on prog.Connections before calling this.
func CollapseTrivialNodes(prog *Program) {
	if prog == nil || len(prog.Funcs) == 0 {
		return
	}

	dead := make([]bool, len(prog.Funcs))

	for collapseStep(prog.Funcs, prog.Connections, prog.StreamPorts, dead) {
	}

	compacted := prog.Funcs[:0]
	for funcIdx := range prog.Funcs {
		if !dead[funcIdx] {
			compacted = append(compacted, prog.Funcs[funcIdx])
		}
	}
	prog.Funcs = compacted
}

type collapseIndex struct {
	streamNodes  map[int]bool
	inOwner      map[PortAddr]int
	outOwner     map[PortAddr]int
	inCount      map[PortAddr]int
	singleSender map[PortAddr]PortAddr
}

func buildCollapseIndex(funcs []FuncCall, conns map[PortAddr]PortAddr, dead []bool) collapseIndex {
	idx := collapseIndex{
		inOwner:      make(map[PortAddr]int, len(conns)),
		outOwner:     make(map[PortAddr]int, len(conns)),
		inCount:      make(map[PortAddr]int, len(conns)),
		singleSender: make(map[PortAddr]PortAddr, len(conns)),
	}

	for funcIdx := range funcs {
		if dead[funcIdx] {
			continue
		}
		for _, port := range funcs[funcIdx].IO.In {
			idx.inOwner[port] = funcIdx
		}
		for _, port := range funcs[funcIdx].IO.Out {
			idx.outOwner[port] = funcIdx
		}
	}

	for src, dst := range conns {
		idx.inCount[dst]++
		idx.singleSender[dst] = src
	}

	return idx
}

// collapseStep finds one rewrite that preserves all instrumented stream edges.
func collapseStep(funcs []FuncCall, conns map[PortAddr]PortAddr, streamPorts map[PortAddr]struct{}, dead []bool) bool {
	idx := buildCollapseIndex(funcs, conns, dead)
	if len(streamPorts) > 0 {
		idx.streamNodes = make(map[int]bool)
		for receiver := range streamPorts {
			if node, ok := idx.inOwner[receiver]; ok {
				idx.streamNodes[node] = true
			}
			if node, ok := idx.outOwner[idx.singleSender[receiver]]; ok {
				idx.streamNodes[node] = true
			}
		}
	}

	for funcIdx := range funcs {
		if dead[funcIdx] || idx.streamNodes[funcIdx] {
			continue
		}
		if collapseFunc(funcIdx, funcs, conns, dead, idx) {
			return true
		}
	}

	return false
}

func collapseFunc(
	funcIdx int,
	funcs []FuncCall,
	conns map[PortAddr]PortAddr,
	dead []bool,
	idx collapseIndex,
) bool {
	switch funcs[funcIdx].Ref {
	case "fan_out":
		return tryPruneFanOutDel(funcIdx, funcs, conns, dead, idx) ||
			tryCollapseSingleSlot(funcIdx, funcs, conns, dead, idx) ||
			tryFlattenFanOut(funcIdx, funcs, conns, dead, idx)
	case "fan_in":
		return tryCollapseSingleSlot(funcIdx, funcs, conns, dead, idx) ||
			tryFlattenFanIn(funcIdx, funcs, conns, dead, idx)
	default:
		return false
	}
}

func isStandardFanOut(call *FuncCall) bool {
	if len(call.IO.In) != 1 || len(call.IO.Out) == 0 {
		return false
	}
	for _, port := range call.IO.Out {
		if !port.IsArray {
			return false
		}
	}
	return true
}

func isStandardFanIn(call *FuncCall) bool {
	if len(call.IO.Out) != 1 || len(call.IO.In) == 0 {
		return false
	}
	for _, port := range call.IO.In {
		if !port.IsArray {
			return false
		}
	}
	return true
}

func liveDelOwner(dst PortAddr, funcs []FuncCall, dead []bool, idx collapseIndex) (int, bool) {
	dstIdx, ok := idx.inOwner[dst]
	if !ok || dead[dstIdx] || funcs[dstIdx].Ref != "del" {
		return 0, false
	}
	return dstIdx, true
}

func reindexOutSlots(base PortAddr, targets []PortAddr, conns map[PortAddr]PortAddr) []PortAddr {
	newOuts := make([]PortAddr, len(targets))
	for slotIdx, target := range targets {
		slot := PortAddr{
			Path:    base.Path,
			Port:    base.Port,
			Idx:     uint8(slotIdx), // #nosec G115 -- caller enforces len(targets) <= maxArrayPortSlots (256)
			IsArray: true,
		}
		newOuts[slotIdx] = slot
		conns[slot] = target
	}
	return newOuts
}

func reindexInSlots(base PortAddr, senders []PortAddr, conns map[PortAddr]PortAddr) []PortAddr {
	newIns := make([]PortAddr, len(senders))
	for slotIdx, sender := range senders {
		slot := PortAddr{
			Path:    base.Path,
			Port:    base.Port,
			Idx:     uint8(slotIdx), // #nosec G115 -- caller enforces len(senders) <= maxArrayPortSlots (256)
			IsArray: true,
		}
		newIns[slotIdx] = slot
		conns[sender] = slot
	}
	return newIns
}

func tryPruneFanOutDel(
	funcIdx int,
	funcs []FuncCall,
	conns map[PortAddr]PortAddr,
	dead []bool,
	idx collapseIndex,
) bool {
	call := &funcs[funcIdx]
	if !isStandardFanOut(call) {
		return false
	}

	hasDel := false
	for _, outAddr := range call.IO.Out {
		dst, ok := conns[outAddr]
		if !ok {
			return false
		}
		if _, isDel := liveDelOwner(dst, funcs, dead, idx); isDel {
			hasDel = true
		}
	}
	if !hasDel {
		return false
	}

	baseOut := call.IO.Out[0]
	keptTargets := make([]PortAddr, 0, len(call.IO.Out))
	for _, outAddr := range call.IO.Out {
		dst := conns[outAddr]
		delete(conns, outAddr)

		if dstIdx, isDel := liveDelOwner(dst, funcs, dead, idx); isDel {
			idx.inCount[dst]--
			if idx.inCount[dst] == 0 {
				dead[dstIdx] = true
			}
			continue
		}
		keptTargets = append(keptTargets, dst)
	}

	if len(keptTargets) == 0 {
		// All fan_out outputs were del; replace fan_out with del.
		call.Ref = "del"
		call.IO.Out = nil
		return true
	}

	call.IO.Out = reindexOutSlots(baseOut, keptTargets, conns)
	return true
}

func tryCollapseSingleSlot(
	funcIdx int,
	funcs []FuncCall,
	conns map[PortAddr]PortAddr,
	dead []bool,
	idx collapseIndex,
) bool {
	call := &funcs[funcIdx]
	if len(call.IO.In) != 1 || len(call.IO.Out) != 1 {
		return false
	}

	inAddr := call.IO.In[0]
	outAddr := call.IO.Out[0]
	dst, hasDst := conns[outAddr]
	if idx.inCount[inAddr] != 1 || !hasDst {
		return false
	}

	src := idx.singleSender[inAddr]
	if src == outAddr || dst == inAddr {
		return false
	}

	delete(conns, outAddr)
	conns[src] = dst
	dead[funcIdx] = true
	return true
}

func canFlattenFanOutChild(
	parentIdx int,
	childIdx int,
	dst PortAddr,
	funcs []FuncCall,
	conns map[PortAddr]PortAddr,
	dead []bool,
	idx collapseIndex,
) bool {
	if childIdx == parentIdx || dead[childIdx] || idx.streamNodes[childIdx] || funcs[childIdx].Ref != "fan_out" {
		return false
	}

	parent := &funcs[parentIdx]
	child := &funcs[childIdx]
	if !isStandardFanOut(child) || idx.inCount[dst] != 1 {
		return false
	}
	if len(parent.IO.Out)-1+len(child.IO.Out) > maxArrayPortSlots {
		return false
	}

	// Verify child outputs exist and do not introduce a direct self-loop on parent.
	for _, childOut := range child.IO.Out {
		childDst, exists := conns[childOut]
		if !exists || childDst == parent.IO.In[0] {
			return false
		}
	}
	return true
}

func tryFlattenFanOut(
	parentIdx int,
	funcs []FuncCall,
	conns map[PortAddr]PortAddr,
	dead []bool,
	idx collapseIndex,
) bool {
	parent := &funcs[parentIdx]
	if !isStandardFanOut(parent) {
		return false
	}

	for _, outAddr := range parent.IO.Out {
		if _, ok := conns[outAddr]; !ok {
			return false
		}
	}

	for slotIdx, outAddr := range parent.IO.Out {
		dst := conns[outAddr]
		childIdx, ok := idx.inOwner[dst]
		if !ok || !canFlattenFanOutChild(parentIdx, childIdx, dst, funcs, conns, dead, idx) {
			continue
		}

		flattenFanOutSlot(parent, &funcs[childIdx], slotIdx, conns)
		dead[childIdx] = true
		return true
	}

	return false
}

func flattenFanOutSlot(
	parent *FuncCall,
	child *FuncCall,
	slotIdx int,
	conns map[PortAddr]PortAddr,
) {
	baseOut := parent.IO.Out[0]
	newTargets := make([]PortAddr, 0, len(parent.IO.Out)-1+len(child.IO.Out))
	for outIdx, pOut := range parent.IO.Out {
		if outIdx == slotIdx {
			delete(conns, pOut)
			for _, cOut := range child.IO.Out {
				newTargets = append(newTargets, conns[cOut])
				delete(conns, cOut)
			}
		} else {
			newTargets = append(newTargets, conns[pOut])
			delete(conns, pOut)
		}
	}
	parent.IO.Out = reindexOutSlots(baseOut, newTargets, conns)
}

func canFlattenFanInChild(
	parentIdx int,
	childIdx int,
	funcs []FuncCall,
	dead []bool,
	idx collapseIndex,
) bool {
	if childIdx == parentIdx || dead[childIdx] || idx.streamNodes[childIdx] || funcs[childIdx].Ref != "fan_in" {
		return false
	}

	parent := &funcs[parentIdx]
	child := &funcs[childIdx]
	if !isStandardFanIn(child) {
		return false
	}
	if len(parent.IO.In)-1+len(child.IO.In) > maxArrayPortSlots {
		return false
	}

	// Verify every child input slot has a unique sender and does not create a direct self-loop.
	for _, childIn := range child.IO.In {
		if idx.inCount[childIn] != 1 || idx.singleSender[childIn] == parent.IO.Out[0] {
			return false
		}
	}
	return true
}

func tryFlattenFanIn(
	parentIdx int,
	funcs []FuncCall,
	conns map[PortAddr]PortAddr,
	dead []bool,
	idx collapseIndex,
) bool {
	parent := &funcs[parentIdx]
	if !isStandardFanIn(parent) {
		return false
	}

	for _, inAddr := range parent.IO.In {
		if idx.inCount[inAddr] != 1 {
			return false
		}
	}

	for slotIdx, inAddr := range parent.IO.In {
		src := idx.singleSender[inAddr]
		childIdx, ok := idx.outOwner[src]
		if !ok || !canFlattenFanInChild(parentIdx, childIdx, funcs, dead, idx) {
			continue
		}

		delete(conns, src)
		flattenFanInSlot(parent, &funcs[childIdx], slotIdx, conns, idx)
		dead[childIdx] = true
		return true
	}

	return false
}

func flattenFanInSlot(
	parent *FuncCall,
	child *FuncCall,
	slotIdx int,
	conns map[PortAddr]PortAddr,
	idx collapseIndex,
) {
	baseIn := parent.IO.In[0]
	newSenders := make([]PortAddr, 0, len(parent.IO.In)-1+len(child.IO.In))
	for inIdx, pIn := range parent.IO.In {
		if inIdx == slotIdx {
			for _, cIn := range child.IO.In {
				newSenders = append(newSenders, idx.singleSender[cIn])
			}
		} else {
			newSenders = append(newSenders, idx.singleSender[pIn])
		}
	}
	parent.IO.In = reindexInSlots(baseIn, newSenders, conns)
}
