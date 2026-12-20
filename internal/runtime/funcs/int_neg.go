package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type intNeg struct{}

func (intNeg) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createCheckedUnaryFunc(io, messages.IntNegate)
}
