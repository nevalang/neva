package desugarer

import (
	"fmt"
	"maps"
	"slices"

	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

type unusedOutportsResult struct {
	delNodes           map[string]src.Node
	virtualConnections []src.Connection
}

func (d *Desugarer) handleUnusedOutports(
	unusedOutports nodeOutportsUsed,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	meta core.Meta,
) unusedOutportsResult {
	// Each unused outport needs its own Del node because handleUnusedOutports
	// runs after desugarNetwork: connecting multiple senders to a single Del
	// inport would skip fan-in desugaring and leave unconnected channels.
	delNodes := make(map[string]src.Node, unusedOutports.len())
	voidConns := make([]src.Connection, 0, unusedOutports.len())

	for _, nodeName := range slices.Sorted(maps.Keys(unusedOutports.m)) {
		for _, portName := range slices.Sorted(maps.Keys(unusedOutports.m[nodeName])) {
			d.delCounter++
			delNodeName := fmt.Sprintf("__del__%d", d.delCounter)

			delNodes[delNodeName] = src.Node{
				EntityRef: core.EntityRef{
					Pkg:  "builtin",
					Name: "Del",
					Meta: meta,
				},
				Meta: meta,
			}

			voidConns = append(voidConns, src.Connection{
				Senders: []src.ConnectionSender{
					{
						PortAddr: &src.PortAddr{
							Node: nodeName,
							Port: portName,
							Meta: meta,
						},
						Meta: meta,
					},
				},
				Receivers: []src.ConnectionReceiver{
					{
						PortAddr: &src.PortAddr{
							Node: delNodeName,
							Port: "data",
							Meta: meta,
						},
						Meta: meta,
					},
				},
				Meta: meta,
			})
		}
	}

	return unusedOutportsResult{
		delNodes:           delNodes,
		virtualConnections: voidConns,
	}
}

//nolint:gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (Desugarer) findUnusedOutports(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	component src.Component,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	usedNodePorts nodeOutportsUsed,
) nodeOutportsUsed {
	unusedOutports := newNodePortsMap()

	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for nodeName, node := range component.Nodes {
		entity, _, err := scope.Entity(node.EntityRef)
		if err != nil {
			continue
		}
		if entity.Kind != src.InterfaceEntity && entity.Kind != src.ComponentEntity {
			continue
		}

		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		var io src.IO
		if entity.Kind == src.InterfaceEntity {
			io = entity.Interface.IO
		} else {
			if len(entity.Component) == 1 {
				io = entity.Component[0].IO
			} else {
				io = entity.Component[*node.OverloadIndex].IO
			}
		}

		for outportName := range io.Out {
			ok := usedNodePorts.get(nodeName, outportName)
			if !ok {
				unusedOutports.set(nodeName, outportName)
			}
		}
	}

	if unusedOutports.len() == 0 {
		return nodeOutportsUsed{}
	}

	return unusedOutports
}

type nodeOutportsUsed struct {
	m map[string]map[string]struct{}
}

func (n nodeOutportsUsed) set(node string, outport string) {
	if n.m[node] == nil {
		n.m[node] = map[string]struct{}{}
	}
	n.m[node][outport] = struct{}{}
}

func (n nodeOutportsUsed) get(node, port string) bool {
	ports, ok := n.m[node]
	if !ok {
		return false
	}
	_, ok = ports[port]
	return ok
}

func (n nodeOutportsUsed) len() int {
	return len(n.m)
}

func newNodePortsMap() nodeOutportsUsed {
	return nodeOutportsUsed{
		m: map[string]map[string]struct{}{},
	}
}
