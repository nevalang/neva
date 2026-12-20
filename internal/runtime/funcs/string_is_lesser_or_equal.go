package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// strIsLesserOrEqual reports whether the left string is lexicographically less than or equal to the right one.
type strIsLesserOrEqual struct{}

// Create sends the result of StringIsLesserOrEqual for every received pair of operands.
func (strIsLesserOrEqual) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createBinaryFuncConcurrent(io, func(left messages.Msg, right messages.Msg) messages.Msg {
		return messages.StringIsLesserOrEqual(left, right)
	})
}
