// File hash_test.go tests IsComposite and structural message hashing used by
// NEVADEBUG=msg_immutability=1.

package messages

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestIsComposite checks that scalar messages return false and slice/map/container
// messages whose backing storage could be mutated return true.
func TestIsComposite(t *testing.T) {
	t.Parallel()

	require.False(t, IsComposite(nil))
	require.False(t, IsComposite(NewBoolMsg(true)))
	require.False(t, IsComposite(NewIntMsg(1)))
	require.False(t, IsComposite(NewFloatMsg(1.5)))
	require.False(t, IsComposite(NewStringMsg("hi")))

	require.True(t, IsComposite(NewBytesMsg([]byte("hi"))))
	require.True(t, IsComposite(NewListIntMsg([]int64{1, 2})))
	require.True(t, IsComposite(NewDictStringMsg(map[string]string{"a": "b"})))
	require.True(t, IsComposite(NewStructMsg([]StructField{NewStructField("x", NewIntMsg(1))})))
	require.True(t, IsComposite(NewUnionMsg("Tag", NewIntMsg(1))))
}

// TestHashDetectsMutations verifies that mutating backing Go storage changes
// the structural hash, that dict hashing is order-independent, and that typed
// and untyped containers with equal elements produce identical hashes.
func TestHashDetectsMutations(t *testing.T) {
	t.Parallel()

	t.Run("typed int list", func(t *testing.T) {
		t.Parallel()
		backing := []int64{1, 2, 3}
		msg := NewListIntMsg(backing)
		before := Hash(msg)
		backing[1] = 99
		require.NotEqual(t, before, Hash(msg))
	})

	t.Run("untyped list", func(t *testing.T) {
		t.Parallel()
		backing := []Msg{NewIntMsg(1), NewStringMsg("a")}
		msg := NewUntypedListMsg(backing)
		before := Hash(msg)
		backing[0] = NewIntMsg(2)
		require.NotEqual(t, before, Hash(msg))
	})

	t.Run("typed string dict", func(t *testing.T) {
		t.Parallel()
		backing := map[string]string{"a": "1", "b": "2", "c": "3"}
		msg := NewDictStringMsg(backing)
		before := Hash(msg)
		// Stability across repeated calls despite Go's randomized map iteration.
		for range 20 {
			require.Equal(t, before, Hash(msg))
		}
		backing["b"] = "changed"
		require.NotEqual(t, before, Hash(msg))
	})

	t.Run("untyped dict", func(t *testing.T) {
		t.Parallel()
		backing := map[string]Msg{"k1": NewIntMsg(10), "k2": NewBoolMsg(true)}
		msg := NewUntypedDictMsg(backing)
		before := Hash(msg)
		backing["k3"] = NewIntMsg(30)
		require.NotEqual(t, before, Hash(msg))
	})

	t.Run("bytes", func(t *testing.T) {
		t.Parallel()
		backing := []byte("hello")
		msg := NewBytesMsg(backing)
		before := Hash(msg)
		backing[0] = 'H'
		require.NotEqual(t, before, Hash(msg))
	})

	t.Run("nested struct and union", func(t *testing.T) {
		t.Parallel()
		backing := []int64{10, 20}
		nested := NewStructMsg([]StructField{
			NewStructField("items", NewUnionMsg("Some", NewListIntMsg(backing))),
		})
		before := Hash(nested)
		backing[0] = 42
		require.NotEqual(t, before, Hash(nested))
	})

	t.Run("typed and untyped equivalent lists match", func(t *testing.T) {
		t.Parallel()
		typed := NewListIntMsg([]int64{1, 2, 3})
		untyped := NewUntypedListMsg([]Msg{NewIntMsg(1), NewIntMsg(2), NewIntMsg(3)})
		require.Equal(t, Hash(typed), Hash(untyped))
	})

	t.Run("typed and untyped equivalent dicts match", func(t *testing.T) {
		t.Parallel()
		typed := NewDictIntMsg(map[string]int64{"a": 1, "b": 2})
		untyped := NewUntypedDictMsg(map[string]Msg{"a": NewIntMsg(1), "b": NewIntMsg(2)})
		require.Equal(t, Hash(typed), Hash(untyped))
	})
}
