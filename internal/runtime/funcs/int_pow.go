package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type intPow struct{}

func (intPow) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createCheckedBinaryFunc(io, messages.IntPower)
}
