package typesystem

import (
	"fmt"
	"strings"

	"github.com/nevalang/neva/pkg/core"
)

// ErrorKind names the type rule that an Error reports. Kinds are errors
// themselves, so callers match them with errors.Is(err, ErrDiffRefs).
//
// The type system returns data, not user text: the analyzer knows which port,
// node, or constant is involved and words the diagnostic from Error's fields
// (see docs/developer/compiler-errors.md).
//
//nolint:errname // Kinds are error values matched with errors.Is, like syscall.Errno.
type ErrorKind uint8

// Resolution.
const (
	ErrInvalidExpr        ErrorKind = iota + 1 // Got: the malformed expression.
	ErrScope                                   // Name: the unresolved reference.
	ErrInstArgsCount                           // Name: the generic entity, if known; GotCount, WantCount.
	ErrIncompatArg                             // Name: the parameter; Got: the argument; Want: the constraint.
	ErrUnresolvedArg                           // Got: the argument.
	ErrConstr                                  // Name: the parameter.
	ErrUnionUnresolvedEl                       // Name: the union tag.
	ErrRecFieldUnresolved                      // Name: the struct field.
	ErrInvalidDef                              // Name: the definition's reference.
	ErrTerminator                              // Cause: the recursion check failure.
)

// Subtyping. Got is the subtype and Want the supertype unless noted.
const (
	ErrDiffKinds        ErrorKind = iota + 32
	ErrDiffRefs                   // Got, Want.
	ErrArgsCount                  // GotCount, WantCount.
	ErrArgNotSubtype              // Got, Want: the type arguments; Name: the base type, e.g. list.
	ErrStructLen                  // GotCount, WantCount.
	ErrStructField                // Name: the field.
	ErrStructNoField              // Name: the missing field.
	ErrUnionArg                   // Got.
	ErrUnionsLen                  // GotCount, WantCount.
	ErrUnionTagNotFound           // Name: the subtype tag missing from the supertype.
	ErrUnionTagPayload            // Name: the tag that has a payload on one side only.
	ErrUnions                     // Name: the tag whose payload is not a subtype.
	ErrDiffLitTypes               // Got, Want.
)

// Recursion. Name is the reference that closes the cycle.
const (
	ErrDirectRecursion ErrorKind = iota + 64
	ErrIndirectRecursion
	ErrUnclassifiedRecursion
	ErrSwapRun
	ErrCounter
)

// Validation.
const (
	ErrExprMustBeInstOrLit ErrorKind = iota + 96
	ErrParamDuplicate                // Name: the parameter.
	ErrParams
	ErrUnionTagType // Name: the union tag.
)

//nolint:gochecknoglobals // Read-only table of kind descriptions.
var errorKindText = map[ErrorKind]string{
	ErrInvalidExpr:           "expression must be valid in order to be resolved",
	ErrScope:                 "can't get type def from scope by ref",
	ErrInstArgsCount:         "wrong number of type arguments",
	ErrIncompatArg:           "argument is not subtype of the parameter's constraint",
	ErrUnresolvedArg:         "can't resolve argument",
	ErrConstr:                "can't resolve constraint",
	ErrUnionUnresolvedEl:     "can't resolve union element",
	ErrRecFieldUnresolved:    "can't resolve struct field",
	ErrInvalidDef:            "invalid definition",
	ErrTerminator:            "recursion terminator",
	ErrDiffKinds:             "subtype and supertype must both be either literals or instances",
	ErrDiffRefs:              "subtype instance must have same ref as supertype",
	ErrArgsCount:             "subtype instance must have >= args than supertype",
	ErrArgNotSubtype:         "subtype arg must be subtype of corresponding supertype arg",
	ErrStructLen:             "subtype struct must contain >= fields than supertype",
	ErrStructField:           "subtype struct field must be subtype of corresponding supertype field",
	ErrStructNoField:         "subtype struct is missing field of supertype",
	ErrUnionArg:              "subtype must be union",
	ErrUnionsLen:             "subtype union must be <= supertype union",
	ErrUnionTagNotFound:      "subtype union tag must exist in supertype union",
	ErrUnionTagPayload:       "subtype union tag has no type but supertype union tag requires one",
	ErrUnions:                "subtype union element must be subtype of supertype union",
	ErrDiffLitTypes:          "subtype and supertype literals must be of the same type",
	ErrDirectRecursion:       "type definition's body must not be directly referenced to itself",
	ErrIndirectRecursion:     "type definition's body must not be indirectly referenced to itself",
	ErrUnclassifiedRecursion: "could not classify recursive trace",
	ErrSwapRun:               "couldn't do test run with swapped trace",
	ErrCounter:               "recursive calls counter limit exceeded",
	ErrExprMustBeInstOrLit:   "expr must be either literal or instantiation, not both and not neither",
	ErrParamDuplicate:        "params must have unique names",
	ErrParams:                "bad params",
	ErrUnionTagType:          "union tag type must be valid",
}

func (k ErrorKind) Error() string {
	if text, ok := errorKindText[k]; ok {
		return text
	}
	return fmt.Sprintf("type error %d", uint8(k))
}

// Error is a type-system failure with the data needed to explain it. Which
// fields are set depends on Kind; see the kind constants.
//
//nolint:errname // Package-qualified as ts.Error.
type Error struct {
	Got, Want *Expr  // The two compared types: subtype and supertype.
	Cause     error  // A more specific failure underneath, if any.
	Name      string // Reference, parameter, struct field, or union tag.
	// Meta is the source location of the expression that failed, when known.
	// The type system only carries it; it is the analyzer that reports it.
	Meta      core.Meta
	GotCount  int
	WantCount int
	Kind      ErrorKind
}

// Error renders a developer-facing description. User-facing text is written by
// the analyzer from the fields.
func (e *Error) Error() string {
	var builder strings.Builder
	builder.WriteString(e.Kind.Error())

	switch e.Kind { //nolint:exhaustive // Remaining kinds have no details.
	case ErrInstArgsCount, ErrArgsCount, ErrStructLen, ErrUnionsLen:
		if e.Name != "" {
			fmt.Fprintf(&builder, " for '%s'", e.Name)
		}
		fmt.Fprintf(&builder, ": want %d, got %d", e.WantCount, e.GotCount)
	case ErrDiffKinds:
		fmt.Fprintf(&builder, ": expression %v, constraint %v", e.Got, e.Want)
	case ErrRecFieldUnresolved, ErrStructNoField, ErrParamDuplicate,
		ErrDirectRecursion, ErrIndirectRecursion, ErrUnclassifiedRecursion:
		fmt.Fprintf(&builder, ": %s", e.Name)
	case ErrUnionTagNotFound, ErrUnionTagPayload, ErrUnions, ErrUnionTagType:
		fmt.Fprintf(&builder, ": tag %s", e.Name)
	case ErrStructField:
		fmt.Fprintf(&builder, ": field '%s'", e.Name)
	case ErrDiffRefs, ErrArgNotSubtype, ErrDiffLitTypes:
		fmt.Fprintf(&builder, ": got %v, want %v", e.Got, e.Want)
	case ErrInvalidExpr, ErrUnionArg:
		if e.Got != nil {
			fmt.Fprintf(&builder, ": got %v", e.Got)
		}
	}

	if e.Cause != nil {
		builder.WriteString(": ")
		builder.WriteString(e.Cause.Error())
	}

	return builder.String()
}

// Unwrap returns the more specific failure underneath, if any.
func (e *Error) Unwrap() error {
	return e.Cause
}

// Is reports whether target is this error's kind.
func (e *Error) Is(target error) bool {
	kind, ok := target.(ErrorKind)
	return ok && kind == e.Kind
}
