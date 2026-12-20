package messages

import (
	"math"
	"math/big"
	"testing"
)

const (
	maxInt = math.MaxInt64
	minInt = math.MinInt64
)

// intBinaryCase is one integer operation with either its exact result or the
// error text the runtime prints after "panic: ".
type intBinaryCase struct {
	name    string
	wantErr string
	left    int64
	right   int64
	want    int64
}

// TestIntArithmeticBoundaries checks every checked binary operation on both
// sides of its int64 boundary: the last representable result must pass and the
// first unrepresentable one must fail instead of wrapping or crashing.
func TestIntArithmeticBoundaries(t *testing.T) {
	t.Parallel()

	operations := []struct {
		name  string
		apply func(left, right Msg) (IntMsg, error)
		cases []intBinaryCase
	}{
		{name: "add", apply: IntAdd, cases: []intBinaryCase{
			{name: "small", left: 7, right: 5, want: 12},
			{name: "max", left: maxInt - 1, right: 1, want: maxInt},
			{name: "min", left: minInt + 1, right: -1, want: minInt},
			{name: "mixed signs never overflow", left: maxInt, right: minInt, want: -1},
			{name: "positive overflow", left: maxInt, right: 1, wantErr: "integer overflow: 9223372036854775807 + 1"},
			{name: "negative overflow", left: minInt, right: -1, wantErr: "integer overflow: -9223372036854775808 + -1"},
		}},
		{name: "sub", apply: IntSubtract, cases: []intBinaryCase{
			{name: "small", left: 7, right: 5, want: 2},
			{name: "min", left: minInt + 1, right: 1, want: minInt},
			{name: "max", left: -1, right: minInt, want: maxInt},
			{name: "negative overflow", left: minInt, right: 1, wantErr: "integer overflow: -9223372036854775808 - 1"},
			{name: "positive overflow", left: 0, right: minInt, wantErr: "integer overflow: 0 - -9223372036854775808"},
		}},
		{name: "mul", apply: IntMultiply, cases: []intBinaryCase{
			{name: "small", left: 7, right: -5, want: -35},
			{name: "zero", left: minInt, right: 0, want: 0},
			{name: "min by one", left: minInt, right: 1, want: minInt},
			{name: "min as product", left: 1 << 62, right: -2, want: minInt},
			{name: "max as product", left: 3, right: 3074457345618258602, want: 9223372036854775806},
			{name: "positive overflow", left: 1 << 62, right: 2, wantErr: "integer overflow: 4611686018427387904 * 2"},
			{name: "two negatives overflow", left: minInt, right: -1, wantErr: "integer overflow: -9223372036854775808 * -1"},
			{name: "negative overflow", left: maxInt, right: -2, wantErr: "integer overflow: 9223372036854775807 * -2"},
			{name: "large overflow", left: maxInt, right: maxInt, wantErr: "integer overflow: 9223372036854775807 * 9223372036854775807"},
		}},
		{name: "div", apply: IntDivide, cases: []intBinaryCase{
			{name: "truncates toward zero", left: -7, right: 2, want: -3},
			{name: "min by one", left: minInt, right: 1, want: minInt},
			{name: "max by minus one", left: maxInt, right: -1, want: -maxInt},
			{name: "by zero", left: 10, right: 0, wantErr: "integer division by zero: 10 / 0"},
			{name: "min by minus one", left: minInt, right: -1, wantErr: "integer overflow: -9223372036854775808 / -1"},
		}},
		{name: "mod", apply: IntModulo, cases: []intBinaryCase{
			{name: "sign follows dividend", left: -7, right: 3, want: -1},
			{name: "min by minus one is exact", left: minInt, right: -1, want: 0},
			{name: "by zero", left: 10, right: 0, wantErr: "integer division by zero: 10 % 0"},
		}},
		{name: "pow", apply: IntPower, cases: []intBinaryCase{
			{name: "positive", left: 2, right: 10, want: 1024},
			{name: "zero exponent", left: 7, right: 0, want: 1},
			{name: "negative exponent preserves existing behavior", left: 7, right: -1, want: 1},
			{name: "largest power of two", left: 2, right: 62, want: 1 << 62},
			{name: "min as power", left: -2, right: 63, want: minInt},
			{name: "largest power of three", left: 3, right: 39, want: 4052555153018976267},
			{name: "one never overflows", left: 1, right: maxInt, want: 1},
			{name: "minus one never overflows", left: -1, right: maxInt, want: -1},
			{name: "power of two overflow", left: 2, right: 63, wantErr: "integer overflow: 2 ** 63"},
			{name: "power of three overflow", left: 3, right: 40, wantErr: "integer overflow: 3 ** 40"},
			{name: "negative base overflow", left: -2, right: 64, wantErr: "integer overflow: -2 ** 64"},
		}},
		{name: "lsh", apply: IntShiftLeft, cases: []intBinaryCase{
			{name: "zero amount", left: 5, right: 0, want: 5},
			{name: "into sign bit", left: 1, right: 63, want: minInt},
			{name: "discards bits shifted out", left: 3, right: 63, want: minInt},
			{name: "amount 64 yields zero", left: -1, right: 64, want: 0},
			{name: "huge amount yields zero", left: maxInt, right: maxInt, want: 0},
			{name: "amount -1", left: 1, right: -1, wantErr: "negative shift amount: 1 << -1"},
			{name: "min amount", left: 1, right: minInt, wantErr: "negative shift amount: 1 << -9223372036854775808"},
		}},
		{name: "rsh", apply: IntShiftRight, cases: []intBinaryCase{
			{name: "zero amount", left: -5, right: 0, want: -5},
			{name: "floors negative", left: -5, right: 1, want: -3},
			{name: "amount 63 of min", left: minInt, right: 63, want: -1},
			{name: "amount 64 of positive", left: maxInt, right: 64, want: 0},
			{name: "amount 64 of negative", left: -1, right: 64, want: -1},
			{name: "huge amount of negative", left: minInt, right: maxInt, want: -1},
			{name: "amount -1", left: 8, right: -1, wantErr: "negative shift amount: 8 >> -1"},
		}},
	}

	for _, operation := range operations {
		for _, test := range operation.cases {
			t.Run(operation.name+"/"+test.name, func(t *testing.T) {
				t.Parallel()
				got, err := operation.apply(NewIntMsg(test.left), NewIntMsg(test.right))
				assertIntResult(t, got, err, test.want, test.wantErr)
			})
		}
	}
}

// TestIntUnaryBoundaries checks increment, decrement, and negation at the
// int64 boundaries.
func TestIntUnaryBoundaries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		apply   func(Msg) (IntMsg, error)
		name    string
		wantErr string
		value   int64
		want    int64
	}{
		{name: "inc max-1", apply: IntIncrement, value: maxInt - 1, want: maxInt},
		{name: "inc min", apply: IntIncrement, value: minInt, want: minInt + 1},
		{name: "inc max", apply: IntIncrement, value: maxInt, wantErr: "integer overflow: 9223372036854775807 + 1"},
		{name: "dec min+1", apply: IntDecrement, value: minInt + 1, want: minInt},
		{name: "dec max", apply: IntDecrement, value: maxInt, want: maxInt - 1},
		{name: "dec min", apply: IntDecrement, value: minInt, wantErr: "integer overflow: -9223372036854775808 - 1"},
		{name: "neg max", apply: IntNegate, value: maxInt, want: -maxInt},
		{name: "neg min+1", apply: IntNegate, value: minInt + 1, want: maxInt},
		{name: "neg min", apply: IntNegate, value: minInt, wantErr: "integer overflow: -(-9223372036854775808)"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := test.apply(NewIntMsg(test.value))
			assertIntResult(t, got, err, test.want, test.wantErr)
		})
	}
}

// TestIntFromFloatBoundaries checks float-to-int truncation on both sides of
// the int64 range and for NaN and infinities, whose Go conversion is
// platform-dependent.
func TestIntFromFloatBoundaries(t *testing.T) {
	t.Parallel()

	largestBelowTwo63 := math.Nextafter(0x1p63, 0) // 2^63 - 1024
	tests := []struct {
		name    string
		wantErr string
		value   float64
		want    int64
	}{
		{name: "truncates positive", value: 2.9, want: 2},
		{name: "truncates negative toward zero", value: -2.9, want: -2},
		{name: "negative fraction", value: -0.5, want: 0},
		{name: "min int exactly", value: -0x1p63, want: minInt},
		{name: "largest float below 2^63", value: largestBelowTwo63, want: int64(largestBelowTwo63)},
		{name: "2^63", value: 0x1p63, wantErr: "float out of int range: 9.223372036854776e+18"},
		{name: "below min int", value: math.Nextafter(-0x1p63, math.Inf(-1)), wantErr: "float out of int range: -9.223372036854778e+18"},
		{name: "large", value: 1e300, wantErr: "float out of int range: 1e+300"},
		{name: "NaN", value: math.NaN(), wantErr: "float out of int range: NaN"},
		{name: "+Inf", value: math.Inf(1), wantErr: "float out of int range: +Inf"},
		{name: "-Inf", value: math.Inf(-1), wantErr: "float out of int range: -Inf"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := IntFromFloat(NewFloatMsg(test.value))
			assertIntResult(t, got, err, test.want, test.wantErr)
		})
	}
}

// FuzzIntMultiply compares the division-free overflow check with a reference
// that detects overflow by dividing the wrapped product back.
func FuzzIntMultiply(f *testing.F) {
	for _, seed := range [][2]int64{{0, 0}, {minInt, -1}, {maxInt, 2}, {1 << 32, 1 << 31}, {-(1 << 32), 1 << 31}} {
		f.Add(seed[0], seed[1])
	}

	f.Fuzz(func(t *testing.T, left, right int64) {
		wrapped := left * right
		wantOK := left == 0 || (wrapped/left == right && (left != -1 || right != minInt))
		got, ok := mulInt64(left, right)
		if ok != wantOK || (ok && got != wrapped) {
			t.Fatalf("mulInt64(%d, %d) = %d, %t; want %d, %t", left, right, got, ok, wrapped, wantOK)
		}
	})
}

// FuzzIntPower compares checked exponentiation, including its unchecked fast
// path, with an exact math/big reference.
func FuzzIntPower(f *testing.F) {
	for _, seed := range [][2]int64{{2, 62}, {2, 63}, {-2, 63}, {3, 39}, {3, 40}, {minInt, 1}, {-1, maxInt}, {7, -1}} {
		f.Add(seed[0], seed[1])
	}

	f.Fuzz(func(t *testing.T, base, exponent int64) {
		if exponent > 200 {
			exponent %= 200 // keeps the big.Int reference cheap; |base| >= 2 overflows long before
		}
		want := big.NewInt(1)
		if exponent >= 0 {
			want.Exp(big.NewInt(base), big.NewInt(exponent), nil)
		}
		wantOK := want.IsInt64()
		got, ok := powInt64(base, exponent)
		if ok != wantOK || (ok && got != want.Int64()) {
			t.Fatalf("powInt64(%d, %d) = %d, %t; want %s, %t", base, exponent, got, ok, want, wantOK)
		}
	})
}

func assertIntResult(t *testing.T, got IntMsg, err error, want int64, wantErr string) {
	t.Helper()
	if wantErr != "" {
		if err == nil {
			t.Fatalf("got %d, want error %q", got.Int(), wantErr)
		}
		if err.Error() != wantErr {
			t.Fatalf("error = %q, want %q", err.Error(), wantErr)
		}
		return
	}
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Int() != want {
		t.Fatalf("got %d, want %d", got.Int(), want)
	}
}
