package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// floatIsGreaterOrEqual reports whether the left float is greater than or equal to the right one.
type floatIsGreaterOrEqual struct{}

// Create sends the result of FloatIsGreaterOrEqual for every received pair of operands.
func (floatIsGreaterOrEqual) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createBinaryFuncConcurrent(io, func(left messages.Msg, right messages.Msg) messages.Msg {
		return messages.FloatIsGreaterOrEqual(left, right)
	})
}
