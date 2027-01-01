//go:build !race

package messages

import "testing"

func assertZeroAllocs(t *testing.T, name string, fn func()) {
	t.Helper()

	const runs = 100

	// Warm up outside measurement so one-time initialization is excluded.
	fn()

	got := testing.AllocsPerRun(runs, fn)
	if got != 0 {
		t.Fatalf("%s: got %.2f allocs/run, want 0", name, got)
	}
}

func TestScalarOpsAllocsRegression(t *testing.T) {
	// Do not call t.Parallel(): testing.AllocsPerRun measures process-wide allocations.
	var (
		intLeft   Msg = NewIntMsg(42)
		intRight  Msg = NewIntMsg(7)
		floatLeft Msg = NewFloatMsg(3.5)
		floatRgt  Msg = NewFloatMsg(2.0)
		boolLeft  Msg = NewBoolMsg(true)
		boolRight Msg = NewBoolMsg(false)
		strLeft   Msg = NewStringMsg("hello")
		strRight  Msg = NewStringMsg("hello")
	)

	assertZeroAllocs(t, "IntAdd", func() {
		res, err := IntAdd(intLeft, intRight)
		if err != nil {
			t.Fatal(err)
		}
		intSink = res.Int()
	})
	assertZeroAllocs(t, "IntSubtract", func() {
		res, err := IntSubtract(intLeft, intRight)
		if err != nil {
			t.Fatal(err)
		}
		intSink = res.Int()
	})
	assertZeroAllocs(t, "IntMultiply", func() {
		res, err := IntMultiply(intLeft, intRight)
		if err != nil {
			t.Fatal(err)
		}
		intSink = res.Int()
	})
	assertZeroAllocs(t, "IntIncrement", func() {
		res, err := IntIncrement(intLeft)
		if err != nil {
			t.Fatal(err)
		}
		intSink = res.Int()
	})
	assertZeroAllocs(t, "IntIsLesser", func() {
		boolSink = IntIsLesser(intLeft, intRight).Bool()
	})
	assertZeroAllocs(t, "IntIsGreater", func() {
		boolSink = IntIsGreater(intLeft, intRight).Bool()
	})
	assertZeroAllocs(t, "FloatAdd", func() {
		floatSink = FloatAdd(floatLeft, floatRgt).Float()
	})
	assertZeroAllocs(t, "FloatMultiply", func() {
		floatSink = FloatMultiply(floatLeft, floatRgt).Float()
	})
	assertZeroAllocs(t, "BoolAnd", func() {
		boolSink = BoolAnd(boolLeft, boolRight).Bool()
	})
	assertZeroAllocs(t, "BoolNot", func() {
		boolSink = BoolNot(boolLeft).Bool()
	})
	assertZeroAllocs(t, "Equal(IntMsg)", func() {
		boolSink = Equal(intLeft, intRight)
	})
	assertZeroAllocs(t, "Equal(FloatMsg)", func() {
		boolSink = Equal(floatLeft, floatRgt)
	})
	assertZeroAllocs(t, "Equal(BoolMsg)", func() {
		boolSink = Equal(boolLeft, boolRight)
	})
	assertZeroAllocs(t, "Equal(StringMsg)", func() {
		boolSink = Equal(strLeft, strRight)
	})
}

func TestCollectionAccessAllocsRegression(t *testing.T) {
	// Do not call t.Parallel(): testing.AllocsPerRun measures process-wide allocations.
	listMsg := NewListIntMsg([]int64{1, 2, 3, 4, 5, 6, 7, 8})
	dictMsg := NewDictIntMsg(map[string]int64{"a": 1, "b": 2, "c": 3})

	assertZeroAllocs(t, "ListAsInts", func() {
		items, ok := ListAsInts(listMsg.List())
		if !ok {
			t.Fatal("expected typed int list")
		}
		var sum int64
		for _, v := range items {
			sum += v
		}
		intSink = sum
	})

	assertZeroAllocs(t, "DictAsInts", func() {
		entries, ok := DictAsInts(dictMsg.Dict())
		if !ok {
			t.Fatal("expected typed int dict")
		}
		intSink = entries["b"]
	})
}
