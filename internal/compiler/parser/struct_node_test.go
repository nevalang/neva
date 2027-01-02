package parser

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParser_ParseFile_StructNodeName(t *testing.T) {
	t.Run("declarations and type arguments", func(t *testing.T) {
		text := []byte(`
type User struct {
	age int
	name string
	pet struct { name string }
}

def Main(start any) (stop any) {
	struct Struct<User>
	inline Struct<struct { value int }>
	wrap Wrap {
		struct Struct<User>
	}
	---
	:start -> struct:name
	struct:msg -> :stop
}
`)
		got, err := New().parseFile(location.ModRef, location.Package, location.Filename, text)
		require.Nil(t, err)

		fields := got.Entities["User"].Type.BodyExpr.Lit.Struct
		require.Len(t, fields, 3)
		require.Equal(t, "int", fields["age"].Inst.Ref.Name)
		require.Equal(t, "string", fields["name"].Inst.Ref.Name)
		require.Equal(t, "string", fields["pet"].Lit.Struct["name"].Inst.Ref.Name)

		nodes := got.Entities["Main"].Component[0].Nodes
		require.Contains(t, nodes, "struct")
		require.Equal(t, "Struct", nodes["struct"].EntityRef.Name)
		require.Equal(t, "User", nodes["struct"].TypeArgs[0].Inst.Ref.Name)
		require.Equal(t, "int", nodes["inline"].TypeArgs[0].Lit.Struct["value"].Inst.Ref.Name)
		require.Contains(t, nodes["wrap"].DIArgs, "struct")
		require.Equal(t, "Struct", nodes["wrap"].DIArgs["struct"].EntityRef.Name)
	})

	for _, addr := range []string{"struct", "struct:msg", "struct[0]", "struct:msg[0]", "struct:msg[*]"} {
		t.Run(addr, func(t *testing.T) {
			text := []byte("def Main(start any) (stop any) {\n" +
				"struct Struct<any>\n---\n:start -> " + addr + "\n" +
				addr + " -> :stop\n:start -> " + addr + " -> :stop\n}")
			got, err := New().parseFile(location.ModRef, location.Package, location.Filename, text)
			require.Nil(t, err)

			net := got.Entities["Main"].Component[0].Net
			require.Len(t, net, 3)
			require.Equal(t, "struct", net[0].Receivers[0].PortAddr.Node)
			require.Equal(t, "struct", net[1].Senders[0].PortAddr.Node)
			require.Equal(t, "struct", net[2].Receivers[0].ChainedConnection.Senders[0].PortAddr.Node)
		})
	}
}

func TestParser_ParseFile_StructTypeSyntax(t *testing.T) {
	t.Run("empty struct with newline before brace", func(t *testing.T) {
		got, err := New().parseFile(location.ModRef, location.Package, location.Filename, []byte("type Empty struct\n{}\n"))
		require.Nil(t, err)
		require.NotNil(t, got.Entities["Empty"].Type.BodyExpr.Lit)
		require.Empty(t, got.Entities["Empty"].Type.BodyExpr.Lit.Struct)
	})

	for _, text := range []string{"type User struct", "type User struct { age }", "type User struct { age int"} {
		t.Run(text, func(t *testing.T) {
			_, err := New().parseFile(location.ModRef, location.Package, location.Filename, []byte(text))
			require.NotNil(t, err)
		})
	}
}
