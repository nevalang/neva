package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type intBitwiseLsh struct{}

// Create shifts the left operand left by the right operand's bits; a negative
// amount is a program panic.
func (intBitwiseLsh) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createCheckedBinaryFunc(io, messages.IntShiftLeft)
}
