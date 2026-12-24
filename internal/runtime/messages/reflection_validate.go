package messages

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ReflectTypeValidateMsg checks that value conforms to the compiler-resolved
// structural type descriptor expected. It returns nil on match or a descriptive
// error explaining the expected type, actual message type, and failing path.
func ReflectTypeValidateMsg(value Msg, expected ReflectType) error {
	if len(expected.Nodes) == 0 {
		return errors.New("reflect type must contain a root node at index 0")
	}
	return reflectTypeValidateNode(value, expected, 0)
}

func reflectTypeValidateNode(value Msg, expected ReflectType, nodeIdx int64) error {
	if value == nil {
		return fmt.Errorf("expected %s, got <nil>", formatReflectType(expected, nodeIdx))
	}

	kind := expected.Nodes[nodeIdx].Kind
	if matched, handled := matchScalarMsg(value, kind); handled {
		if matched {
			return nil
		}
		return fmt.Errorf("expected %s, got %s", formatReflectType(expected, nodeIdx), describeMsgType(value))
	}

	//nolint:exhaustive // Scalar kinds are handled above in matchScalarMsg.
	switch kind {
	case ReflectTypeList:
		return reflectTypeValidateList(value, expected, nodeIdx)
	case ReflectTypeDict:
		return reflectTypeValidateDict(value, expected, nodeIdx)
	case ReflectTypeStruct:
		return reflectTypeValidateStruct(value, expected, nodeIdx)
	case ReflectTypeUnion:
		return reflectTypeValidateUnion(value, expected, nodeIdx)
	default:
		return fmt.Errorf("unknown type node kind %q", kind)
	}
}

func matchScalarMsg(value Msg, kind ReflectTypeKind) (bool, bool) {
	//nolint:exhaustive // Composite kinds are handled by the caller.
	switch kind {
	case ReflectTypeAny:
		return true, true
	case ReflectTypeBool:
		_, ok := value.(BoolMsg)
		return ok, true
	case ReflectTypeInt:
		_, ok := value.(IntMsg)
		return ok, true
	case ReflectTypeFloat:
		_, ok := value.(FloatMsg)
		return ok, true
	case ReflectTypeString:
		_, ok := value.(StringMsg)
		return ok, true
	case ReflectTypeBytes:
		_, ok := value.(BytesMsg)
		return ok, true
	default:
		return false, false
	}
}

func typedListScalarKind(listVal ListMsg) (ReflectTypeKind, string, bool) {
	switch listVal.(type) {
	case boolListMsg:
		return ReflectTypeBool, "list<bool>", true
	case intListMsg:
		return ReflectTypeInt, "list<int>", true
	case floatListMsg:
		return ReflectTypeFloat, "list<float>", true
	case stringListMsg:
		return ReflectTypeString, "list<string>", true
	default:
		return "", "", false
	}
}

func reflectTypeValidateList(value Msg, expected ReflectType, nodeIdx int64) error {
	listVal, isList := value.(ListMsg)
	if !isList {
		return fmt.Errorf("expected %s, got %s", formatReflectType(expected, nodeIdx), describeMsgType(value))
	}

	itemIdx := expected.Nodes[nodeIdx].Item
	itemKind := expected.Nodes[itemIdx].Kind

	if scalarKind, desc, isTyped := typedListScalarKind(listVal); isTyped {
		if itemKind == scalarKind || itemKind == ReflectTypeAny {
			return nil
		}
		return fmt.Errorf("expected %s, got %s", formatReflectType(expected, nodeIdx), desc)
	}

	untyped, ok := listVal.(untypedListMsg)
	if !ok {
		return fmt.Errorf("expected %s, got %s", formatReflectType(expected, nodeIdx), describeMsgType(value))
	}
	for index, elem := range untyped.v {
		if err := reflectTypeValidateNode(elem, expected, itemIdx); err != nil {
			return fmt.Errorf("list[%d]: %w", index, err)
		}
	}
	return nil
}

func typedDictScalarKind(dictVal DictMsg) (ReflectTypeKind, string, bool) {
	switch dictVal.(type) {
	case boolDictMsg:
		return ReflectTypeBool, "dict<bool>", true
	case intDictMsg:
		return ReflectTypeInt, "dict<int>", true
	case floatDictMsg:
		return ReflectTypeFloat, "dict<float>", true
	case stringDictMsg:
		return ReflectTypeString, "dict<string>", true
	default:
		return "", "", false
	}
}

func reflectTypeValidateDict(value Msg, expected ReflectType, nodeIdx int64) error {
	dictVal, isDict := value.(DictMsg)
	if !isDict {
		return fmt.Errorf("expected %s, got %s", formatReflectType(expected, nodeIdx), describeMsgType(value))
	}

	itemIdx := expected.Nodes[nodeIdx].Item
	itemKind := expected.Nodes[itemIdx].Kind

	if scalarKind, desc, isTyped := typedDictScalarKind(dictVal); isTyped {
		if itemKind == scalarKind || itemKind == ReflectTypeAny {
			return nil
		}
		return fmt.Errorf("expected %s, got %s", formatReflectType(expected, nodeIdx), desc)
	}

	untyped, ok := dictVal.(untypedDictMsg)
	if !ok {
		return fmt.Errorf("expected %s, got %s", formatReflectType(expected, nodeIdx), describeMsgType(value))
	}
	keys := make([]string, 0, len(untyped.v))
	for key := range untyped.v {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if err := reflectTypeValidateNode(untyped.v[key], expected, itemIdx); err != nil {
			return fmt.Errorf("dict[%q]: %w", key, err)
		}
	}
	return nil
}

func reflectTypeValidateStruct(value Msg, expected ReflectType, nodeIdx int64) error {
	structVal, ok := value.(StructMsg)
	if !ok {
		return fmt.Errorf("expected %s, got %s", formatReflectType(expected, nodeIdx), describeMsgType(value))
	}

	// Neva uses structural subtyping for structs: every declared field must be
	// present with a matching value, while extra fields are permitted.
	for _, field := range expected.Nodes[nodeIdx].Fields {
		fieldVal, found := structVal.get(field.Name)
		if !found {
			return fmt.Errorf(
				"missing struct field %q (expected %s)",
				field.Name,
				formatReflectType(expected, field.Node),
			)
		}
		if err := reflectTypeValidateNode(fieldVal, expected, field.Node); err != nil {
			return fmt.Errorf("field %q: %w", field.Name, err)
		}
	}
	return nil
}

func reflectTypeValidateUnion(value Msg, expected ReflectType, nodeIdx int64) error {
	unionVal, ok := AsUnion(value)
	if !ok {
		return fmt.Errorf("expected %s, got %s", formatReflectType(expected, nodeIdx), describeMsgType(value))
	}

	cases := expected.Nodes[nodeIdx].Cases
	for _, unionCase := range cases {
		if unionCase.Tag != unionVal.Tag() {
			continue
		}
		if unionCase.Data == nil {
			// A tag-only union case observes only the tag; any payload carried
			// by a structural subtype is safely ignored.
			return nil
		}
		if unionVal.Data() == nil {
			return fmt.Errorf(
				"union tag %q: expected %s payload, got no payload",
				unionCase.Tag,
				formatReflectType(expected, *unionCase.Data),
			)
		}
		if err := reflectTypeValidateNode(unionVal.Data(), expected, *unionCase.Data); err != nil {
			return fmt.Errorf("union tag %q: %w", unionCase.Tag, err)
		}
		return nil
	}

	tags := make([]string, len(cases))
	for i, unionCase := range cases {
		tags[i] = unionCase.Tag
	}
	return fmt.Errorf(
		"unexpected union tag %q (expected one of: %s)",
		unionVal.Tag(),
		strings.Join(tags, ", "),
	)
}

func formatReflectType(expected ReflectType, nodeIdx int64) string {
	return formatReflectTypeRec(expected, nodeIdx, map[int64]bool{})
}

func formatScalarReflectType(kind ReflectTypeKind) (string, bool) {
	//nolint:exhaustive // Composite kinds are formatted by formatReflectTypeRec.
	switch kind {
	case ReflectTypeAny:
		return "any", true
	case ReflectTypeBool:
		return "bool", true
	case ReflectTypeInt:
		return "int", true
	case ReflectTypeFloat:
		return "float", true
	case ReflectTypeString:
		return "string", true
	case ReflectTypeBytes:
		return "bytes", true
	default:
		return "", false
	}
}

func formatReflectTypeRec(expected ReflectType, nodeIdx int64, visiting map[int64]bool) string {
	if visiting[nodeIdx] {
		return "<recursive>"
	}

	node := expected.Nodes[nodeIdx]
	if scalar, ok := formatScalarReflectType(node.Kind); ok {
		return scalar
	}

	visiting[nodeIdx] = true
	defer delete(visiting, nodeIdx)

	//nolint:exhaustive // Scalar kinds are handled above in formatScalarReflectType.
	switch node.Kind {
	case ReflectTypeList:
		return "list<" + formatReflectTypeRec(expected, node.Item, visiting) + ">"
	case ReflectTypeDict:
		return "dict<" + formatReflectTypeRec(expected, node.Item, visiting) + ">"
	case ReflectTypeStruct:
		parts := make([]string, len(node.Fields))
		for i, field := range node.Fields {
			parts[i] = field.Name + ": " + formatReflectTypeRec(expected, field.Node, visiting)
		}
		return "struct{" + strings.Join(parts, ", ") + "}"
	case ReflectTypeUnion:
		parts := make([]string, len(node.Cases))
		for i, unionCase := range node.Cases {
			if unionCase.Data == nil {
				parts[i] = unionCase.Tag
			} else {
				parts[i] = unionCase.Tag + " " + formatReflectTypeRec(expected, *unionCase.Data, visiting)
			}
		}
		return "union{" + strings.Join(parts, ", ") + "}"
	default:
		return string(node.Kind)
	}
}

func describeScalarMsgType(value Msg) (string, bool) {
	switch value.(type) {
	case BoolMsg:
		return "bool", true
	case IntMsg:
		return "int", true
	case FloatMsg:
		return "float", true
	case StringMsg:
		return "string", true
	case BytesMsg:
		return "bytes", true
	default:
		return "", false
	}
}

func describeMsgType(value Msg) string {
	if value == nil {
		return "<nil>"
	}
	if scalar, ok := describeScalarMsgType(value); ok {
		return scalar
	}
	if listVal, ok := value.(ListMsg); ok {
		if _, desc, isTyped := typedListScalarKind(listVal); isTyped {
			return desc
		}
		return "list"
	}
	if dictVal, ok := value.(DictMsg); ok {
		if _, desc, isTyped := typedDictScalarKind(dictVal); isTyped {
			return desc
		}
		return "dict"
	}
	switch typed := value.(type) {
	case StructMsg:
		names := make([]string, len(typed.fields))
		for i, field := range typed.fields {
			names[i] = field.name
		}
		sort.Strings(names)
		return "struct{" + strings.Join(names, ", ") + "}"
	case UnionMsg:
		if typed.data == nil {
			return fmt.Sprintf("union(%s)", typed.tag)
		}
		return fmt.Sprintf("union(%s %s)", typed.tag, describeMsgType(typed.data))
	default:
		return fmt.Sprintf("%T", value)
	}
}
