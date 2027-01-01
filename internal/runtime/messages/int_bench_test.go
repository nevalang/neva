package messages

import "testing"

// int_bench_test.go measures the cost of integer arithmetic on the hot path.

var (
	benchIntSink IntMsg
	errBenchSink error
)

func BenchmarkIntAdd(b *testing.B) {
	var left, right Msg = NewIntMsg(1_000_003), NewIntMsg(7)
	for b.Loop() {
		benchIntSink, errBenchSink = IntAdd(left, right)
	}
}

func BenchmarkIntSubtract(b *testing.B) {
	var left, right Msg = NewIntMsg(1_000_003), NewIntMsg(7)
	for b.Loop() {
		benchIntSink, errBenchSink = IntSubtract(left, right)
	}
}

func BenchmarkIntMultiply(b *testing.B) {
	var left, right Msg = NewIntMsg(1_000_003), NewIntMsg(-7)
	for b.Loop() {
		benchIntSink, errBenchSink = IntMultiply(left, right)
	}
}

func BenchmarkIntDivide(b *testing.B) {
	var left, right Msg = NewIntMsg(1_000_003), NewIntMsg(7)
	for b.Loop() {
		benchIntSink, errBenchSink = IntDivide(left, right)
	}
}

func BenchmarkIntModulo(b *testing.B) {
	var left, right Msg = NewIntMsg(1_000_003), NewIntMsg(7)
	for b.Loop() {
		benchIntSink, errBenchSink = IntModulo(left, right)
	}
}

func BenchmarkIntPower(b *testing.B) {
	var base, exponent Msg = NewIntMsg(3), NewIntMsg(39)
	for b.Loop() {
		benchIntSink, errBenchSink = IntPower(base, exponent)
	}
}

func BenchmarkIntIncrement(b *testing.B) {
	var value Msg = NewIntMsg(1_000_003)
	for b.Loop() {
		benchIntSink, errBenchSink = IntIncrement(value)
	}
}

func BenchmarkIntDecrement(b *testing.B) {
	var value Msg = NewIntMsg(1_000_003)
	for b.Loop() {
		benchIntSink, errBenchSink = IntDecrement(value)
	}
}

func BenchmarkIntNegate(b *testing.B) {
	var value Msg = NewIntMsg(1_000_003)
	for b.Loop() {
		benchIntSink, errBenchSink = IntNegate(value)
	}
}

func BenchmarkIntPowerSmall(b *testing.B) {
	var base, exponent Msg = NewIntMsg(7), NewIntMsg(5)
	for b.Loop() {
		benchIntSink, errBenchSink = IntPower(base, exponent)
	}
}
