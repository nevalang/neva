package messages

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// errorReflectType builds the recursive std/builtin.error ReflectType descriptor
// (struct{child: union{None, Some <self>}, text: string}) for validation tests.
func errorReflectType() ReflectType {
	self := int64(0)
	return ReflectType{Nodes: []ReflectTypeNode{
		{
			Kind: ReflectTypeStruct,
			Fields: []ReflectStructField{
				{Name: "child", Node: 1},
				{Name: "text", Node: 2},
			},
		},
		{
			Kind: ReflectTypeUnion,
			Cases: []ReflectUnionCase{
				{Tag: "None"},
				{Tag: "Some", Data: &self},
			},
		},
		{Kind: ReflectTypeString},
	}}
}

// streamIntReflectType builds the stream<int> union ReflectType descriptor
// (union{Close, Data int, Open union{None, Some int}}) for validation tests.
func streamIntReflectType() ReflectType {
	intIdx := int64(1)
	maybeIntIdx := int64(2)
	return ReflectType{Nodes: []ReflectTypeNode{
		{
			Kind: ReflectTypeUnion,
			Cases: []ReflectUnionCase{
				{Tag: "Close"},
				{Tag: "Data", Data: &intIdx},
				{Tag: "Open", Data: &maybeIntIdx},
			},
		},
		{Kind: ReflectTypeInt},
		{
			Kind: ReflectTypeUnion,
			Cases: []ReflectUnionCase{
				{Tag: "None"},
				{Tag: "Some", Data: &intIdx},
			},
		},
	}}
}

// TestReflectTypeValidateMsgValid verifies that ReflectTypeValidateMsg accepts
// every valid runtime message representation: scalars, typed and untyped lists
// and dicts, recursive structs/unions, structural struct subtyping with extra
// fields, stream frames, and tag-only union targets.
func TestReflectTypeValidateMsgValid(t *testing.T) {
	t.Parallel()

	leafErr := NewStructMsg([]StructField{
		NewStructField("text", NewStringMsg("inner")),
		NewStructField("child", NewUnionMsg("None", nil)),
	})
	wrappedErr := NewStructMsg([]StructField{
		NewStructField("text", NewStringMsg("outer")),
		NewStructField("child", NewUnionMsg("Some", leafErr)),
	})
	extraFieldStruct := NewStructMsg([]StructField{
		NewStructField("name", NewStringMsg("neva")),
		NewStructField("extra", NewIntMsg(42)),
	})

	tests := []struct {
		name     string
		value    Msg
		expected ReflectType
	}{
		{
			name:     "any accepts int",
			value:    NewIntMsg(1),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeAny}}},
		},
		{
			name:     "any accepts struct",
			value:    NewStructMsg(nil),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeAny}}},
		},
		{
			name:     "bool",
			value:    NewBoolMsg(true),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeBool}}},
		},
		{
			name:     "int",
			value:    NewIntMsg(42),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeInt}}},
		},
		{
			name:     "float",
			value:    NewFloatMsg(3.14),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeFloat}}},
		},
		{
			name:     "string",
			value:    NewStringMsg("hello"),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeString}}},
		},
		{
			name:     "bytes",
			value:    NewBytesMsg([]byte("abc")),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeBytes}}},
		},
		{
			name:     "typed int list",
			value:    NewListIntMsg([]int64{1, 2, 3}),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeList, Item: 1}, {Kind: ReflectTypeInt}}},
		},
		{
			name:     "typed int list as list<any>",
			value:    NewListIntMsg([]int64{1, 2}),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeList, Item: 1}, {Kind: ReflectTypeAny}}},
		},
		{
			name:     "empty untyped list as list<int>",
			value:    NewUntypedListMsg(nil),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeList, Item: 1}, {Kind: ReflectTypeInt}}},
		},
		{
			name:     "untyped list of ints",
			value:    NewUntypedListMsg([]Msg{NewIntMsg(1), NewIntMsg(2)}),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeList, Item: 1}, {Kind: ReflectTypeInt}}},
		},
		{
			name:     "typed string dict",
			value:    NewDictStringMsg(map[string]string{"a": "b"}),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeDict, Item: 1}, {Kind: ReflectTypeString}}},
		},
		{
			name:     "empty untyped dict as dict<int>",
			value:    NewUntypedDictMsg(nil),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeDict, Item: 1}, {Kind: ReflectTypeInt}}},
		},
		{
			name:     "recursive error with None child",
			value:    leafErr,
			expected: errorReflectType(),
		},
		{
			name:     "recursive error with nested Some child",
			value:    wrappedErr,
			expected: errorReflectType(),
		},
		{
			name:  "struct subtyping allows extra fields",
			value: extraFieldStruct,
			expected: ReflectType{Nodes: []ReflectTypeNode{
				{Kind: ReflectTypeStruct, Fields: []ReflectStructField{{Name: "name", Node: 1}}},
				{Kind: ReflectTypeString},
			}},
		},
		{
			name:     "empty struct supertype accepts any struct",
			value:    extraFieldStruct,
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeStruct}}},
		},
		{
			name:     "stream Open None",
			value:    NewStreamOpenMsg(),
			expected: streamIntReflectType(),
		},
		{
			name:     "stream Open Some",
			value:    NewStreamOpenWithSizeHintMsg(10),
			expected: streamIntReflectType(),
		},
		{
			name:     "stream Data int",
			value:    NewStreamDataMsg(NewIntMsg(7)),
			expected: streamIntReflectType(),
		},
		{
			name:     "stream Close",
			value:    NewStreamCloseMsg(),
			expected: streamIntReflectType(),
		},
		{
			name:  "tag-only union destination ignores source payload",
			value: NewUnionMsg("Ping", NewIntMsg(1)),
			expected: ReflectType{Nodes: []ReflectTypeNode{
				{Kind: ReflectTypeUnion, Cases: []ReflectUnionCase{{Tag: "Ping"}}},
			}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			require.NoError(t, ReflectTypeValidateMsg(test.value, test.expected))
		})
	}
}

// TestReflectTypeValidateMsgInvalid verifies that ReflectTypeValidateMsg rejects
// nil values, primitive/container mismatches, missing struct fields, recursive
// nested field errors, and unknown or malformed union tags with actionable paths.
func TestReflectTypeValidateMsgInvalid(t *testing.T) {
	t.Parallel()

	badNestedErr := NewStructMsg([]StructField{
		NewStructField("text", NewStringMsg("outer")),
		NewStructField("child", NewUnionMsg("Some", NewStructMsg([]StructField{
			NewStructField("text", NewIntMsg(123)),
			NewStructField("child", NewUnionMsg("None", nil)),
		}))),
	})

	tests := []struct {
		value    Msg
		name     string
		wantErr  string
		expected ReflectType
	}{
		{
			name:     "nil message on any",
			value:    nil,
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeAny}}},
			wantErr:  "expected any, got <nil>",
		},
		{
			name:     "string on error port",
			value:    NewStringMsg("oops"),
			expected: errorReflectType(),
			wantErr:  "expected struct{child: union{None, Some <recursive>}, text: string}, got string",
		},
		{
			name:     "int on string port",
			value:    NewIntMsg(1),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeString}}},
			wantErr:  "expected string, got int",
		},
		{
			name:     "typed string list on list<int>",
			value:    NewListStringMsg([]string{"a"}),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeList, Item: 1}, {Kind: ReflectTypeInt}}},
			wantErr:  "expected list<int>, got list<string>",
		},
		{
			name:     "untyped list element mismatch",
			value:    NewUntypedListMsg([]Msg{NewIntMsg(1), NewStringMsg("bad")}),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeList, Item: 1}, {Kind: ReflectTypeInt}}},
			wantErr:  "list[1]: expected int, got string",
		},
		{
			name:     "typed bool dict on dict<int>",
			value:    NewDictBoolMsg(map[string]bool{"k": true}),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeDict, Item: 1}, {Kind: ReflectTypeInt}}},
			wantErr:  "expected dict<int>, got dict<bool>",
		},
		{
			name:     "untyped dict value mismatch",
			value:    NewUntypedDictMsg(map[string]Msg{"k": NewStringMsg("bad")}),
			expected: ReflectType{Nodes: []ReflectTypeNode{{Kind: ReflectTypeDict, Item: 1}, {Kind: ReflectTypeInt}}},
			wantErr:  `dict["k"]: expected int, got string`,
		},
		{
			name:     "missing struct field",
			value:    NewStructMsg([]StructField{NewStructField("text", NewStringMsg("only text"))}),
			expected: errorReflectType(),
			wantErr:  `missing struct field "child"`,
		},
		{
			name:     "recursive nested field mismatch",
			value:    badNestedErr,
			expected: errorReflectType(),
			wantErr:  `field "child": union tag "Some": field "text": expected string, got int`,
		},
		{
			name:     "unknown union tag",
			value:    NewUnionMsg("Bogus", nil),
			expected: streamIntReflectType(),
			wantErr:  `unexpected union tag "Bogus" (expected one of: Close, Data, Open)`,
		},
		{
			name:     "union missing required payload",
			value:    NewUnionMsg("Data", nil),
			expected: streamIntReflectType(),
			wantErr:  `union tag "Data": expected int payload, got no payload`,
		},
		{
			name:     "union wrong payload type",
			value:    NewStreamDataMsg(NewStringMsg("wrong")),
			expected: streamIntReflectType(),
			wantErr:  `union tag "Data": expected int, got string`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := ReflectTypeValidateMsg(test.value, test.expected)
			require.ErrorContains(t, err, test.wantErr)
		})
	}
}
