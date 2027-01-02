package typesystem_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg/core"
)

var h ts.Helper

func TestLiteralExpr_Empty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		lit  ts.LitExpr
		name string
		want bool
	}{
		{
			name: "all 2 fields: structs and unions are empty",
			lit:  ts.LitExpr{nil, nil},
			want: true,
		},
		{
			name: "struct not empty",
			lit:  ts.LitExpr{map[string]ts.Expr{}, nil},
			want: false,
		},
		{
			name: "union not empty",
			lit:  ts.LitExpr{nil, map[string]*ts.Expr{}},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.lit.Empty(), tt.want)
		})
	}
}

func TestLiteralExpr_Type(t *testing.T) {
	t.Parallel()

	tests := []struct {
		lit  ts.LitExpr
		name string
		want ts.LiteralType
	}{
		{
			name: "unknown",
			lit:  ts.LitExpr{nil, nil},
			want: ts.EmptyLitType,
		},
		{
			name: "struct",
			lit:  ts.LitExpr{map[string]ts.Expr{}, nil},
			want: ts.StructLitType,
		},
		{
			name: "union",
			lit:  ts.LitExpr{nil, map[string]*ts.Expr{}},
			want: ts.UnionLitType,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.lit.Type(), tt.want)
		})
	}
}

func TestDef_String(t *testing.T) {
	tests := []struct {
		name string
		want string
		def  ts.Def
	}{
		{
			name: "<T_int>_=_list<T>",
			def: h.Def(
				h.Inst("list", h.Inst("T")),
				h.Param("T", h.Inst("int")),
			),
			want: "<T int> = list<T>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.def.String(); got != tt.want {
				t.Errorf("got = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExpr_String(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want string
		expr ts.Expr
	}{
		// insts
		{
			name: "empty_expr_(inst_with_empty_ref_and_no_args)",
			expr: ts.Expr{},
			want: "empty",
		},
		{
			name: "inst_expr_with_non-empty_ref_and_no_args",
			expr: ts.Expr{
				Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}},
			},
			want: "int",
		},
		{
			name: "inst_expr_with_empty_refs_and_with_args",
			expr: ts.Expr{
				Inst: &ts.InstExpr{
					Args: []ts.Expr{
						{
							Inst: &ts.InstExpr{
								Ref: core.EntityRef{Name: "string"},
							},
						},
					},
				},
			},
			want: "<string>",
		},
		{
			name: "inst expr with non-empty refs and with args",
			expr: ts.Expr{
				Inst: &ts.InstExpr{
					Ref: core.EntityRef{Name: "map"},
					Args: []ts.Expr{
						{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "string"}}},
					},
				},
			},
			want: "map<string>",
		},
		{
			name: "inst expr with non-empty refs and with several args",
			expr: ts.Expr{
				Inst: &ts.InstExpr{
					Ref: core.EntityRef{Name: "map"},
					Args: []ts.Expr{
						{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "string"}}},
						{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "bool"}}},
					},
				},
			},
			want: "map<string, bool>",
		},
		{
			name: "inst expr with non-empty refs and with nested arg",
			expr: ts.Expr{
				Inst: &ts.InstExpr{
					Ref: core.EntityRef{Name: "map"},
					Args: []ts.Expr{
						{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "string"}}},
						{
							Inst: &ts.InstExpr{
								Ref: core.EntityRef{Name: "list"},
								Args: []ts.Expr{
									{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "bool"}}},
								},
							},
						},
					},
				},
			},
			want: "map<string, list<bool>>",
		},
		// --- Literals ---
		// struct
		{
			name: "lit expr struct no fields",
			expr: ts.Expr{
				Lit: &ts.LitExpr{
					Struct: map[string]ts.Expr{},
				},
			},
			want: "struct {}",
		},
		{
			name: "lit_expr_struct_with_one_field",
			expr: ts.Expr{
				Lit: &ts.LitExpr{
					Struct: map[string]ts.Expr{
						"name": {
							Inst: &ts.InstExpr{
								Ref: core.EntityRef{Name: "string"},
							},
						},
					},
				},
			},
			want: "struct { name string }",
		},
		// union (tag-only)
		{
			name: "lit expr empty union",
			expr: ts.Expr{
				Lit: &ts.LitExpr{
					Union: map[string]*ts.Expr{},
				},
			},
			want: "union {}",
		},
		{
			name: "lit expr union with one el",
			expr: ts.Expr{
				Lit: &ts.LitExpr{
					Union: map[string]*ts.Expr{
						"Int": nil,
					},
				},
			},
			want: "union { Int }",
		},
		{
			name: "lit expr union with two els",
			expr: ts.Expr{
				Lit: &ts.LitExpr{
					Union: map[string]*ts.Expr{
						"Int": nil,
						"Str": nil,
					},
				},
			},
			want: "union { Int, Str }",
		},
		// unions (tag-and-value)
		{
			name: "lit expr union with one el (tag-and-value)",
			expr: ts.Expr{
				Lit: &ts.LitExpr{
					Union: map[string]*ts.Expr{
						"Int": {Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}}},
					},
				},
			},
			want: "union { Int int }",
		},
		{
			name: "lit expr union with payload spelled like tag",
			expr: ts.Expr{
				Lit: &ts.LitExpr{
					Union: map[string]*ts.Expr{
						"User": {Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "User"}}},
					},
				},
			},
			want: "union { User User }",
		},
		{
			name: "lit expr union with two el (tag-and-value)",
			expr: ts.Expr{
				Lit: &ts.LitExpr{
					Union: map[string]*ts.Expr{
						"Int": {Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}}},
						"Str": {Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "string"}}},
					},
				},
			},
			want: "union { Int int, Str string }",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(
				t, tt.want, tt.expr.String(),
			)
		})
	}
}

// TestExpr_Equal checks structural equality of type expressions, including the
// cases where String prints two different types alike.
func TestExpr_Equal(t *testing.T) {
	t.Parallel()

	ref := func(pkg, name string, line int) ts.Expr {
		return ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{
			Pkg:  pkg,
			Name: name,
			Meta: core.Meta{Start: core.Position{Line: line}},
		}}}
	}
	intAlias := ref("", "Int", 1)
	intType := h.Inst("int")
	floatType := h.Inst("float")

	tests := []struct {
		name string
		a, b ts.Expr
		want bool
	}{
		{
			name: "tag-only union member differs from payload spelled like the tag",
			a:    h.Union(map[string]*ts.Expr{"Int": nil}),
			b:    h.Union(map[string]*ts.Expr{"Int": &intAlias}),
			want: false,
		},
		{
			name: "tag-only union members",
			a:    h.Union(map[string]*ts.Expr{"Int": nil, "Str": nil}),
			b:    h.Union(map[string]*ts.Expr{"Str": nil, "Int": nil}),
			want: true,
		},
		{
			name: "union payload types differ",
			a:    h.Union(map[string]*ts.Expr{"Num": &intType}),
			b:    h.Union(map[string]*ts.Expr{"Num": &floatType}),
			want: false,
		},
		{
			name: "struct fields written in different order",
			a:    h.Struct(map[string]ts.Expr{"name": h.Inst("string"), "age": h.Inst("int")}),
			b:    h.Struct(map[string]ts.Expr{"age": h.Inst("int"), "name": h.Inst("string")}),
			want: true,
		},
		{
			name: "struct field types differ",
			a:    h.Struct(map[string]ts.Expr{"age": h.Inst("int")}),
			b:    h.Struct(map[string]ts.Expr{"age": h.Inst("float")}),
			want: false,
		},
		{
			name: "struct with an extra field",
			a:    h.Struct(map[string]ts.Expr{"age": h.Inst("int")}),
			b:    h.Struct(map[string]ts.Expr{"age": h.Inst("int"), "name": h.Inst("string")}),
			want: false,
		},
		{
			name: "same name from different packages",
			a:    ref("a", "User", 1),
			b:    ref("b", "User", 1),
			want: false,
		},
		{
			name: "source positions are ignored",
			a:    ref("a", "User", 1),
			b:    ref("a", "User", 7),
			want: true,
		},
		{
			name: "type arguments compared recursively",
			a:    h.Inst("list", h.Inst("list", h.Inst("int"))),
			b:    h.Inst("list", h.Inst("list", h.Inst("float"))),
			want: false,
		},
		{
			name: "missing and empty argument lists",
			a:    ts.Expr{Inst: &ts.InstExpr{Ref: core.EntityRef{Name: "int"}}},
			b:    h.Inst("int"),
			want: true,
		},
		{
			name: "instantiation differs from literal",
			a:    h.Inst("int"),
			b:    h.Struct(nil),
			want: false,
		},
		{
			name: "empty struct differs from empty union",
			a:    h.Struct(nil),
			b:    h.Union(nil),
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, tt.a.Equal(tt.b))
			require.Equal(t, tt.want, tt.b.Equal(tt.a))
		})
	}
}
