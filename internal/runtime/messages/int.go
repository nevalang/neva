package messages

import (
	"math"
	"math/bits"
	"strconv"
)

// Int

type IntMsg struct {
	internalMsg
	v int64
}

func (msg IntMsg) Int() int64                   { return msg.v }
func (msg IntMsg) String() string               { return strconv.Itoa(int(msg.v)) }
func (msg IntMsg) MarshalJSON() ([]byte, error) { return []byte(msg.String()), nil }

func NewIntMsg(n int64) IntMsg {
	return IntMsg{
		internalMsg: internalMsg{},
		v:           n,
	}
}

func equalInt(left IntMsg, right Msg) bool {
	return equalIntValue(left.v, right)
}

func equalIntValue(left int64, right Msg) bool {
	rightTyped, ok := right.(IntMsg)
	return ok && left == rightTyped.v
}

// IntArithmeticError reports an integer operation without a defined int result:
// overflow, division by zero, a negative shift amount, or a float outside the
// int range. Neva never wraps or truncates such a result; the runtime turns it
// into a program panic.
type IntArithmeticError struct {
	// Reason names the failure, e.g. "integer overflow" or "negative shift amount".
	Reason string
	// Expression is the failed operation with its operands, e.g. "10 / 0".
	Expression string
}

func (e IntArithmeticError) Error() string { return e.Reason + ": " + e.Expression }

// intOverflow builds the error for a binary operation whose result does not fit
// in int64. It is called only on the failing path, so formatting cost is fine.
func intOverflow(left int64, operator string, right int64) error {
	return IntArithmeticError{
		Reason:     "integer overflow",
		Expression: strconv.FormatInt(left, 10) + " " + operator + " " + strconv.FormatInt(right, 10),
	}
}

// intDivisionByZero builds the error for "/" or "%" with a zero divisor, which
// Go would otherwise report as an unrecoverable runtime panic.
func intDivisionByZero(left int64, operator string) error {
	return IntArithmeticError{
		Reason:     "integer division by zero",
		Expression: strconv.FormatInt(left, 10) + " " + operator + " 0",
	}
}

// IntAdd returns the sum of left and right, or an error if it overflows.
func IntAdd(left, right Msg) (IntMsg, error) {
	augend, addend := left.Int(), right.Int()
	sum := augend + addend
	// Signed addition overflows iff both operands differ in sign from the sum.
	if (sum^augend)&(sum^addend) < 0 {
		return IntMsg{}, intOverflow(augend, "+", addend)
	}
	return NewIntMsg(sum), nil
}

// IntSubtract returns left minus right, or an error if it overflows.
func IntSubtract(left, right Msg) (IntMsg, error) {
	minuend, subtrahend := left.Int(), right.Int()
	difference := minuend - subtrahend
	// Signed subtraction overflows iff the operands differ in sign and the
	// difference differs in sign from the minuend.
	if (minuend^subtrahend)&(minuend^difference) < 0 {
		return IntMsg{}, intOverflow(minuend, "-", subtrahend)
	}
	return NewIntMsg(difference), nil
}

// IntMultiply returns the product of left and right, or an error if it overflows.
func IntMultiply(left, right Msg) (IntMsg, error) {
	multiplicand, multiplier := left.Int(), right.Int()
	product, ok := mulInt64(multiplicand, multiplier)
	if !ok {
		return IntMsg{}, intOverflow(multiplicand, "*", multiplier)
	}
	return NewIntMsg(product), nil
}

// mulInt64 multiplies without a division: it takes the 128-bit unsigned product
// and converts its high word to the signed one. The product fits in int64 iff
// that signed high word is the sign extension of the low word.
//
// #nosec G115 -- the int64/uint64 conversions reinterpret two's-complement bits on purpose.
func mulInt64(left, right int64) (int64, bool) {
	high, low := bits.Mul64(uint64(left), uint64(right))
	if left < 0 {
		high -= uint64(right)
	}
	if right < 0 {
		high -= uint64(left)
	}
	return int64(low), int64(high) == int64(low)>>63
}

// IntDivide returns left divided by right, truncated toward zero. It returns an
// error for a zero divisor and for the one overflowing case, MinInt64 / -1.
func IntDivide(left, right Msg) (IntMsg, error) {
	dividend, divisor := left.Int(), right.Int()
	if divisor == 0 {
		return IntMsg{}, intDivisionByZero(dividend, "/")
	}
	if divisor == -1 && dividend == math.MinInt64 {
		return IntMsg{}, intOverflow(dividend, "/", divisor)
	}
	return NewIntMsg(dividend / divisor), nil
}

// IntModulo returns the remainder of left divided by right, or an error for a
// zero divisor. MinInt64 % -1 is 0 in Go, which is exact, so it needs no check.
func IntModulo(left, right Msg) (IntMsg, error) {
	dividend, divisor := left.Int(), right.Int()
	if divisor == 0 {
		return IntMsg{}, intDivisionByZero(dividend, "%")
	}
	return NewIntMsg(dividend % divisor), nil
}

// IntNegate returns the arithmetic negation of value, or an error for MinInt64,
// whose negation does not fit in int64.
func IntNegate(value Msg) (IntMsg, error) {
	number := value.Int()
	if number == math.MinInt64 {
		return IntMsg{}, IntArithmeticError{
			Reason:     "integer overflow",
			Expression: "-(" + strconv.FormatInt(number, 10) + ")",
		}
	}
	return NewIntMsg(-number), nil
}

// IntIncrement returns value plus one, or an error if it overflows.
func IntIncrement(value Msg) (IntMsg, error) {
	number := value.Int()
	if number == math.MaxInt64 {
		return IntMsg{}, intOverflow(number, "+", 1)
	}
	return NewIntMsg(number + 1), nil
}

// IntDecrement returns value minus one, or an error if it overflows.
func IntDecrement(value Msg) (IntMsg, error) {
	number := value.Int()
	if number == math.MinInt64 {
		return IntMsg{}, intOverflow(number, "-", 1)
	}
	return NewIntMsg(number - 1), nil
}

// IntPower returns base raised to exponent, or an error if it overflows.
// A negative exponent yields 1.
func IntPower(base, exponent Msg) (IntMsg, error) {
	baseValue, exponentValue := base.Int(), exponent.Int()
	result, ok := powInt64(baseValue, exponentValue)
	if !ok {
		return IntMsg{}, intOverflow(baseValue, "**", exponentValue)
	}
	return NewIntMsg(result), nil
}

// powInt64 returns base**exponent and whether it fits in int64. Small operands
// take an unchecked fast path; the rest work on the magnitude of base, so each
// step needs a single check, and the sign and int64 range are applied once.
// A negative exponent yields 1.
//
// #nosec G115 -- the int64/uint64 conversions reinterpret two's-complement bits on purpose.
func powInt64(base, exponent int64) (int64, bool) {
	if exponent < 0 {
		return 1, true
	}

	magnitude := uint64(base)
	if base < 0 {
		magnitude = -magnitude
	}

	// |base| < 2^n, so |base^exponent| < 2^(n*exponent). With n*exponent <= 63
	// no intermediate product overflows and no check is needed.
	if exponent <= 63 && int64(bits.Len64(magnitude))*exponent <= 63 {
		return powInt64Unchecked(base, exponent), true
	}

	result, ok := powUint64Checked(magnitude, exponent)
	if !ok {
		return 0, false
	}
	if base < 0 && exponent&1 == 1 {
		if result > 1<<63 {
			return 0, false
		}
		return int64(-result), true
	}
	if result > math.MaxInt64 {
		return 0, false
	}
	return int64(result), true
}

// powUint64Checked is exponentiation by squaring that reports false once a
// product needs more than 64 bits.
func powUint64Checked(base uint64, exponent int64) (uint64, bool) {
	result := uint64(1)
	for exponent > 0 {
		if exponent&1 == 1 {
			high, low := bits.Mul64(result, base)
			if high != 0 {
				return 0, false
			}
			result = low
		}
		exponent >>= 1
		if exponent == 0 {
			break
		}
		// A remaining exponent bit will multiply this square into the result,
		// so a square that does not fit means the result does not fit either.
		high, low := bits.Mul64(base, base)
		if high != 0 {
			return 0, false
		}
		base = low
	}
	return result, true
}

// powInt64Unchecked is exponentiation by squaring for operands that powInt64
// has already proven cannot overflow.
func powInt64Unchecked(base, exponent int64) int64 {
	result := int64(1)
	for exponent > 0 {
		if exponent&1 == 1 {
			result *= base
		}
		exponent >>= 1
		base *= base
	}
	return result
}

// IntBitwiseAnd returns the bitwise conjunction of left and right.
func IntBitwiseAnd(left, right Msg) IntMsg { return NewIntMsg(left.Int() & right.Int()) }

// IntBitwiseOr returns the bitwise disjunction of left and right.
func IntBitwiseOr(left, right Msg) IntMsg { return NewIntMsg(left.Int() | right.Int()) }

// IntBitwiseXor returns the bitwise exclusive disjunction of left and right.
func IntBitwiseXor(left, right Msg) IntMsg { return NewIntMsg(left.Int() ^ right.Int()) }

// IntShiftLeft returns left shifted left by right bits, filling with zeros. A
// shift is a bit operation, not arithmetic: bits shifted out are discarded and
// never count as overflow, so a shift by 64 or more yields 0, as in Go and in
// Swift's `<<`. Only a negative amount, which has no meaning, is an error.
func IntShiftLeft(left, right Msg) (IntMsg, error) {
	value, amount := left.Int(), right.Int()
	if amount < 0 {
		return IntMsg{}, intNegativeShift(value, "<<", amount)
	}
	return NewIntMsg(value << amount), nil
}

// IntShiftRight returns left shifted right by right bits, preserving the sign.
// The result is floor(left / 2^right), exact for every non-negative amount: it
// is 0 or -1 once the amount reaches 64. A negative amount is an error.
func IntShiftRight(left, right Msg) (IntMsg, error) {
	value, amount := left.Int(), right.Int()
	if amount < 0 {
		return IntMsg{}, intNegativeShift(value, ">>", amount)
	}
	return NewIntMsg(value >> amount), nil
}

// intNegativeShift builds the error for a negative shift amount, which Go would
// otherwise report as an unrecoverable runtime panic.
func intNegativeShift(value int64, operator string, amount int64) error {
	return IntArithmeticError{
		Reason:     "negative shift amount",
		Expression: strconv.FormatInt(value, 10) + " " + operator + " " + strconv.FormatInt(amount, 10),
	}
}

// IntIsGreater reports whether left is greater than right.
func IntIsGreater(left, right Msg) BoolMsg { return NewBoolMsg(left.Int() > right.Int()) }

// IntIsGreaterOrEqual reports whether left is greater than or equal to right.
func IntIsGreaterOrEqual(left, right Msg) BoolMsg { return NewBoolMsg(left.Int() >= right.Int()) }

// IntIsLesser reports whether left is less than right.
func IntIsLesser(left, right Msg) BoolMsg { return NewBoolMsg(left.Int() < right.Int()) }

// IntIsLesserOrEqual reports whether left is less than or equal to right.
func IntIsLesserOrEqual(left, right Msg) BoolMsg { return NewBoolMsg(left.Int() <= right.Int()) }

// IntFromFloat converts value to an integer, discarding the fractional part
// (toward zero). It returns an error for NaN, an infinity, or a value whose
// integer part does not fit in int64: Go leaves that conversion
// implementation-defined, so its result would differ between platforms.
func IntFromFloat(value Msg) (IntMsg, error) {
	number := value.Float()
	// -2^63 and 2^63 are exact float64 values, every float in [-2^63, 2^63)
	// truncates to an int64, and NaN fails both comparisons.
	if !(number >= -0x1p63 && number < 0x1p63) {
		return IntMsg{}, IntArithmeticError{
			Reason:     "float out of int range",
			Expression: strconv.FormatFloat(number, 'g', -1, 64),
		}
	}
	return NewIntMsg(int64(number)), nil
}
