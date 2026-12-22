package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type intBitwiseRsh struct{}

// Create shifts the left operand right by the right operand's bits; a negative
// amount is a program panic.
func (intBitwiseRsh) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createCheckedBinaryFunc(io, messages.IntShiftRight)
}
