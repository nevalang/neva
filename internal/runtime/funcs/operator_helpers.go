package funcs

import (
	"context"
	"fmt"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type binaryOperator func(left messages.Msg, right messages.Msg) messages.Msg

type unaryOperator func(input messages.Msg) messages.Msg

// checkedBinaryOperator is a binary operator that can fail at run time, such as
// integer arithmetic on overflow or division by zero.
type checkedBinaryOperator func(left messages.Msg, right messages.Msg) (messages.IntMsg, error)

// checkedUnaryOperator is a unary operator that can fail at run time, such as
// integer negation of the minimum int.
type checkedUnaryOperator func(input messages.Msg) (messages.IntMsg, error)

func createBinaryFuncConcurrent(runtimeIO runtime.IO, apply binaryOperator) (func(context.Context), error) {
	leftInput, rightInput, resultOutput, err := resolveBinaryPorts(runtimeIO)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		for {
			leftValue, rightValue, ok := receive2(ctx, leftInput, rightInput)
			if !ok {
				return
			}

			if !resultOutput.Send(ctx, apply(leftValue.Msg, rightValue.Msg), leftValue, rightValue) {
				return
			}
		}
	}, nil
}

// createCheckedBinaryFunc is createBinaryFuncConcurrent for an operator whose
// failure is a program panic: the panic message is the operator's error and the
// traces show where both operands came from.
func createCheckedBinaryFunc(runtimeIO runtime.IO, apply checkedBinaryOperator) (func(context.Context), error) {
	leftInput, rightInput, resultOutput, err := resolveBinaryPorts(runtimeIO)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		for {
			leftValue, rightValue, ok := receive2(ctx, leftInput, rightInput)
			if !ok {
				return
			}

			result, err := apply(leftValue.Msg, rightValue.Msg)
			if err != nil {
				panicProgram(ctx, runtimeIO, err.Error(), leftValue, rightValue)
				return
			}

			if !resultOutput.Send(ctx, result, leftValue, rightValue) {
				return
			}
		}
	}, nil
}

func createUnaryFunc(runtimeIO runtime.IO, apply unaryOperator) (func(context.Context), error) {
	dataInput, err := getSingleInport(runtimeIO.In, "data")
	if err != nil {
		return nil, err
	}

	resultOutput, err := getResOutport(runtimeIO.Out)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		for {
			inputValue, available := dataInput.Receive(ctx)
			if !available {
				return
			}

			if !resultOutput.Send(ctx, apply(inputValue.Msg), inputValue) {
				return
			}
		}
	}, nil
}

func resolveBinaryPorts(runtimeIO runtime.IO) (runtime.SingleInport, runtime.SingleInport, runtime.SingleOutport, error) {
	leftInput, err := getSingleInport(runtimeIO.In, "left")
	if err != nil {
		return runtime.SingleInport{}, runtime.SingleInport{}, runtime.SingleOutport{}, err
	}

	rightInput, err := getSingleInport(runtimeIO.In, "right")
	if err != nil {
		return runtime.SingleInport{}, runtime.SingleInport{}, runtime.SingleOutport{}, err
	}

	resultOutput, err := getResOutport(runtimeIO.Out)
	if err != nil {
		return runtime.SingleInport{}, runtime.SingleInport{}, runtime.SingleOutport{}, err
	}

	return leftInput, rightInput, resultOutput, nil
}

func getSingleInport(inports runtime.Inports, portName string) (runtime.SingleInport, error) {
	inport, err := inports.Single(portName)
	if err != nil {
		return runtime.SingleInport{}, fmt.Errorf("resolve inport %q: %w", portName, err)
	}

	return inport, nil
}

func getResOutport(outports runtime.Outports) (runtime.SingleOutport, error) {
	outport, err := outports.Single("res")
	if err != nil {
		return runtime.SingleOutport{}, fmt.Errorf("resolve outport %q: %w", "res", err)
	}

	return outport, nil
}

// createCheckedUnaryFunc is createUnaryFunc for an operator whose failure is a
// program panic with the operator's error and the input's trace.
func createCheckedUnaryFunc(runtimeIO runtime.IO, apply checkedUnaryOperator) (func(context.Context), error) {
	dataInput, err := getSingleInport(runtimeIO.In, "data")
	if err != nil {
		return nil, err
	}

	resultOutput, err := getResOutport(runtimeIO.Out)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		for {
			inputValue, available := dataInput.Receive(ctx)
			if !available {
				return
			}

			result, err := apply(inputValue.Msg)
			if err != nil {
				panicProgram(ctx, runtimeIO, err.Error(), inputValue)
				return
			}

			if !resultOutput.Send(ctx, result, inputValue) {
				return
			}
		}
	}, nil
}
