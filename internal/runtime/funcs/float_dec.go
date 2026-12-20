package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// floatDec decrements a float by one.
type floatDec struct{}

// Create sends the result of FloatDecrement for every received message.
func (floatDec) Create(io runtime.IO, _ messages.Msg) (func(context.Context), error) {
	return createUnaryFunc(io, func(input messages.Msg) messages.Msg {
		return messages.FloatDecrement(input)
	})
}
