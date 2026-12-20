package funcs

import (
	"testing"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// ordering_operators_test.go covers float increments and the inclusive
// float and string comparisons.

// TestFloatIncAndDecProduceExpectedValues checks float increment and decrement.
func TestFloatIncAndDecProduceExpectedValues(t *testing.T) {
	t.Parallel()
	assertUnaryOperatorResult(t, floatInc{}, messages.NewFloatMsg(1.5), messages.NewFloatMsg(2.5))
	assertUnaryOperatorResult(t, floatDec{}, messages.NewFloatMsg(1.5), messages.NewFloatMsg(0.5))
}

// TestInclusiveComparisonsProduceExpectedValues checks Ge and Le on floats
// and strings, including the equal case that separates them from Gt and Lt.
func TestInclusiveComparisonsProduceExpectedValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		creator runtime.FuncCreator
		left    messages.Msg
		right   messages.Msg
		name    string
		want    bool
	}{
		{floatIsGreaterOrEqual{}, messages.NewFloatMsg(2), messages.NewFloatMsg(1), "float ge greater", true},
		{floatIsGreaterOrEqual{}, messages.NewFloatMsg(1), messages.NewFloatMsg(1), "float ge equal", true},
		{floatIsGreaterOrEqual{}, messages.NewFloatMsg(1), messages.NewFloatMsg(2), "float ge lesser", false},
		{floatIsLesserOrEqual{}, messages.NewFloatMsg(1), messages.NewFloatMsg(2), "float le lesser", true},
		{floatIsLesserOrEqual{}, messages.NewFloatMsg(1), messages.NewFloatMsg(1), "float le equal", true},
		{floatIsLesserOrEqual{}, messages.NewFloatMsg(2), messages.NewFloatMsg(1), "float le greater", false},
		{strIsGreaterOrEqual{}, messages.NewStringMsg("b"), messages.NewStringMsg("a"), "string ge greater", true},
		{strIsGreaterOrEqual{}, messages.NewStringMsg("a"), messages.NewStringMsg("a"), "string ge equal", true},
		{strIsGreaterOrEqual{}, messages.NewStringMsg("a"), messages.NewStringMsg("b"), "string ge lesser", false},
		{strIsLesserOrEqual{}, messages.NewStringMsg("a"), messages.NewStringMsg("b"), "string le lesser", true},
		{strIsLesserOrEqual{}, messages.NewStringMsg("a"), messages.NewStringMsg("a"), "string le equal", true},
		{strIsLesserOrEqual{}, messages.NewStringMsg("b"), messages.NewStringMsg("a"), "string le greater", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertBinaryOperatorResult(t, tt.creator, tt.left, tt.right, messages.NewBoolMsg(tt.want))
		})
	}
}
