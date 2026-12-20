package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type intInc struct{}

func (intInc) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createCheckedUnaryFunc(io, messages.IntIncrement)
}
