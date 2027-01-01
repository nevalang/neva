package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type intFromFloat struct{}

// Create truncates data to an int; NaN, an infinity, or a float outside the int
// range is a program panic instead of a platform-dependent result.
func (intFromFloat) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createCheckedUnaryFunc(io, messages.IntFromFloat)
}
