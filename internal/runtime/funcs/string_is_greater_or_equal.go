package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// strIsGreaterOrEqual reports whether the left string is lexicographically greater than or equal to the right one.
type strIsGreaterOrEqual struct{}

// Create sends the result of StringIsGreaterOrEqual for every received pair of operands.
func (strIsGreaterOrEqual) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createBinaryFuncConcurrent(io, func(left messages.Msg, right messages.Msg) messages.Msg {
		return messages.StringIsGreaterOrEqual(left, right)
	})
}
