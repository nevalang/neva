package desugarer

import (
	"testing"

	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestHandleUnusedOutportsCreatesDistinctDelNodes(t *testing.T) {
	t.Parallel()

	unused := newNodePortsMap()
	unused.set("initial_deposit", "interest")
	unused.set("balance_change", "state")

	desugarer := Desugarer{}
	got := desugarer.handleUnusedOutports(unused, core.Meta{})

	require.Len(t, got.delNodes, 2)
	require.Len(t, got.virtualConnections, 2)

	receivers := make(map[string]bool, len(got.virtualConnections))
	for _, conn := range got.virtualConnections {
		require.Len(t, conn.Senders, 1)
		require.Len(t, conn.Receivers, 1)
		recvNode := conn.Receivers[0].PortAddr.Node
		require.Contains(t, got.delNodes, recvNode)
		require.Equal(t, "Del", got.delNodes[recvNode].EntityRef.Name)
		require.Equal(t, "builtin", got.delNodes[recvNode].EntityRef.Pkg)
		require.Equal(t, "data", conn.Receivers[0].PortAddr.Port)
		require.False(t, receivers[recvNode], "each unused outport must connect to its own Del node")
		receivers[recvNode] = true
	}
}
