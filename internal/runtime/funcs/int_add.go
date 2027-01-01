package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type intAdd struct{}

func (intAdd) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createCheckedBinaryFunc(io, messages.IntAdd)
}
