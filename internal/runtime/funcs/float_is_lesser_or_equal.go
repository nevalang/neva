package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// floatIsLesserOrEqual reports whether the left float is less than or equal to the right one.
type floatIsLesserOrEqual struct{}

// Create sends the result of FloatIsLesserOrEqual for every received pair of operands.
func (floatIsLesserOrEqual) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createBinaryFuncConcurrent(io, func(left messages.Msg, right messages.Msg) messages.Msg {
		return messages.FloatIsLesserOrEqual(left, right)
	})
}
