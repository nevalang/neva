package messages

import "testing"

func TestListLen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		list Msg
		name string
		want int
	}{
		{name: "untyped", list: NewUntypedListMsg([]Msg{NewIntMsg(1), NewIntMsg(2)}), want: 2},
		{name: "bool", list: NewListBoolMsg([]bool{true}), want: 1},
		{name: "int", list: NewListIntMsg([]int64{1, 2, 3}), want: 3},
		{name: "float", list: NewListFloatMsg([]float64{}), want: 0},
		{name: "string", list: NewListStringMsg([]string{"one", "two"}), want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := ListLen(tt.list.List()); got != tt.want {
				t.Fatalf("ListLen() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestListToMessageSlice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		list Msg
		want []Msg
	}{
		{
			name: "untyped",
			list: NewListMsg([]Msg{NewStringMsg("one"), NewIntMsg(2)}),
			want: []Msg{NewStringMsg("one"), NewIntMsg(2)},
		},
		{
			name: "bool",
			list: NewListBoolMsg([]bool{true, false}),
			want: []Msg{NewBoolMsg(true), NewBoolMsg(false)},
		},
		{
			name: "int",
			list: NewListIntMsg([]int64{1, 2}),
			want: []Msg{NewIntMsg(1), NewIntMsg(2)},
		},
		{
			name: "float",
			list: NewListFloatMsg([]float64{1.5, 2.5}),
			want: []Msg{NewFloatMsg(1.5), NewFloatMsg(2.5)},
		},
		{
			name: "string",
			list: NewListStringMsg([]string{"one", "two"}),
			want: []Msg{NewStringMsg("one"), NewStringMsg("two")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := ListToMessageSlice(tt.list.List())
			if len(got) != len(tt.want) {
				t.Fatalf("ListToMessageSlice length = %d, want %d", len(got), len(tt.want))
			}
			for i := range got {
				if !Equal(got[i], tt.want[i]) {
					t.Fatalf("ListToMessageSlice[%d] = %v, want %v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestListToMessageSliceTypedResultDoesNotShareStorage(t *testing.T) {
	t.Parallel()

	values := []int64{1, 2}
	boxed := ListToMessageSlice(NewListIntMsg(values).List())
	values[0] = 99

	if got := boxed[0].Int(); got != 1 {
		t.Fatalf("boxed value = %d, want 1", got)
	}
}

func TestListToMessageSliceUntypedReturnsExistingStorage(t *testing.T) {
	t.Parallel()

	values := []Msg{NewIntMsg(1)}
	boxed := ListToMessageSlice(NewUntypedListMsg(values).List())
	boxed[0] = NewIntMsg(2)

	if got := values[0].Int(); got != 2 {
		t.Fatalf("untyped storage value = %d, want 2", got)
	}
}

func TestNewListMsgUsesScalarStorage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		values []Msg
	}{
		{
			name:   "bool",
			values: []Msg{NewBoolMsg(true), NewBoolMsg(false)},
		},
		{
			name:   "int",
			values: []Msg{NewIntMsg(1), NewIntMsg(2)},
		},
		{
			name:   "float",
			values: []Msg{NewFloatMsg(1.5), NewFloatMsg(2.5)},
		},
		{
			name:   "string",
			values: []Msg{NewStringMsg("one"), NewStringMsg("two")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := NewListMsg(tt.values)
			if _, ok := ListAsUntyped(got.List()); ok {
				t.Fatal("NewListMsg result did not use scalar storage")
			}
			if !Equal(got, NewListMsg(tt.values)) {
				t.Fatalf("NewListMsg() = %v, want %v", got, tt.values)
			}
		})
	}
}

func TestNewListMsgFallsBackToUntypedStorage(t *testing.T) {
	t.Parallel()

	for _, values := range [][]Msg{
		nil,
		{NewIntMsg(1), NewStringMsg("two")},
		{NewListIntMsg([]int64{1})},
	} {
		got := NewListMsg(values)
		if _, ok := ListAsUntyped(got.List()); !ok {
			t.Fatalf("NewListMsg(%v) did not use untyped storage", values)
		}
	}
}

func TestNewListMsgDoesNotShareScalarStorage(t *testing.T) {
	t.Parallel()

	values := []Msg{NewIntMsg(1)}
	result := NewListMsg(values)
	values[0] = NewIntMsg(99)

	ints, ok := ListAsInts(result.List())
	if !ok || len(ints) != 1 || ints[0] != 1 {
		t.Fatalf("NewListMsg result = %v, want typed [1]", result)
	}
}

func TestListAt(t *testing.T) {
	t.Parallel()

	list := NewListIntMsg([]int64{10, 20, 30}).List()
	item, found := ListAt(list, -2)
	if !found || item.Int() != 20 {
		t.Fatalf("ListAt(-2) = (%v, %t), want (20, true)", item, found)
	}

	_, found = ListAt(list, 3)
	if found {
		t.Fatal("ListAt(3) found = true, want false")
	}
}

func TestListSlicePreservesRepresentationAndClampsCapacity(t *testing.T) {
	t.Parallel()

	t.Run("int", testListSliceInt)
	t.Run("float", testListSliceFloat)
	t.Run("bool", testListSliceBool)
	t.Run("string", testListSliceString)
	t.Run("untyped", testListSliceUntyped)
	t.Run("bounds", testListSliceBounds)
}

func testListSliceInt(t *testing.T) {
	t.Parallel()

	values := []int64{1, 2, 3, 4, 5}
	sliced := ListSlice(NewListIntMsg(values).List(), 1, 3)
	result, ok := ListAsInts(sliced.List())
	if !ok {
		t.Fatal("ListSlice() did not preserve typed integer storage")
	}
	if len(result) != 2 || cap(result) != 2 || result[0] != 2 || result[1] != 3 {
		t.Fatalf("ListSlice int = %v (cap %d), want [2 3] (cap 2)", result, cap(result))
	}

	// Even a raw Go append into the sliced view must allocate a new array
	// rather than overwriting elements beyond end in the original backing array.
	_ = append(result, 999)
	if values[3] != 4 {
		t.Fatalf("original backing array was mutated: values[3] = %d, want 4", values[3])
	}
}

func testListSliceFloat(t *testing.T) {
	t.Parallel()

	values := []float64{1.5, 2.5, 3.5, 4.5}
	sliced := ListSlice(NewListFloatMsg(values).List(), 1, 3)
	result, ok := ListAsFloats(sliced.List())
	if !ok {
		t.Fatal("ListSlice() did not preserve typed float storage")
	}
	if len(result) != 2 || cap(result) != 2 || result[0] != 2.5 || result[1] != 3.5 {
		t.Fatalf("ListSlice float = %v (cap %d), want [2.5 3.5] (cap 2)", result, cap(result))
	}
}

func testListSliceBool(t *testing.T) {
	t.Parallel()

	values := []bool{true, false, true, false}
	sliced := ListSlice(NewListBoolMsg(values).List(), 1, 3)
	result, ok := ListAsBools(sliced.List())
	if !ok {
		t.Fatal("ListSlice() did not preserve typed bool storage")
	}
	if len(result) != 2 || cap(result) != 2 || result[0] || !result[1] {
		t.Fatalf("ListSlice bool = %v (cap %d), want [false true] (cap 2)", result, cap(result))
	}
}

func testListSliceString(t *testing.T) {
	t.Parallel()

	values := []string{"a", "b", "c", "d"}
	sliced := ListSlice(NewListStringMsg(values).List(), 1, 3)
	result, ok := ListAsStrings(sliced.List())
	if !ok {
		t.Fatal("ListSlice() did not preserve typed string storage")
	}
	if len(result) != 2 || cap(result) != 2 || result[0] != "b" || result[1] != "c" {
		t.Fatalf("ListSlice string = %v (cap %d), want [b c] (cap 2)", result, cap(result))
	}
}

func testListSliceUntyped(t *testing.T) {
	t.Parallel()

	values := []Msg{
		NewStructMsg([]StructField{NewStructField("id", NewIntMsg(1))}),
		NewStructMsg([]StructField{NewStructField("id", NewIntMsg(2))}),
		NewStructMsg([]StructField{NewStructField("id", NewIntMsg(3))}),
		NewStructMsg([]StructField{NewStructField("id", NewIntMsg(4))}),
	}
	sliced := ListSlice(NewUntypedListMsg(values).List(), 1, 3)
	result, ok := ListAsUntyped(sliced.List())
	if !ok {
		t.Fatal("ListSlice() did not preserve untyped storage")
	}
	if len(result) != 2 || cap(result) != 2 {
		t.Fatalf("ListSlice untyped len=%d cap=%d, want len=2 cap=2", len(result), cap(result))
	}
	if !Equal(result[0], values[1]) || !Equal(result[1], values[2]) {
		t.Fatalf("ListSlice untyped values = %v, want [%v %v]", result, values[1], values[2])
	}
}

func testListSliceBounds(t *testing.T) {
	t.Parallel()

	orig := NewListIntMsg([]int64{1, 2, 3, 4, 5}).List()
	sliced := ListSlice(orig, -3, 99)
	result, ok := ListAsInts(sliced.List())
	if !ok || len(result) != 3 || cap(result) != 3 || result[0] != 3 || result[2] != 5 {
		t.Fatalf("ListSlice(-3, 99) = %v (cap %d), want [3 4 5] (cap 3)", result, cap(result))
	}

	empty := ListSlice(NewListMsg([]Msg{NewIntMsg(1), NewIntMsg(2)}).List(), 2, 1)
	if got := ListLen(empty.List()); got != 0 {
		t.Fatalf("ListSlice reversed range length = %d, want 0", got)
	}
	emptyInts, ok := ListAsInts(ListSlice(orig, 2, 2).List())
	if !ok || emptyInts != nil {
		t.Fatalf("ListSlice(2, 2) = %#v (ok=%t), want nil typed slice", emptyInts, ok)
	}
}

func TestListSliceImmutabilityWithAppendPrependConcat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		orig      Msg
		extra     Msg
		extraList Msg
		wantOrig  Msg
		wantSlice Msg
		name      string
	}{
		{
			name:      "int",
			orig:      NewListIntMsg([]int64{1, 2, 3, 4, 5}),
			extra:     NewIntMsg(99),
			extraList: NewListIntMsg([]int64{88, 77}),
			wantOrig:  NewListIntMsg([]int64{1, 2, 3, 4, 5}),
			wantSlice: NewListIntMsg([]int64{2, 3}),
		},
		{
			name:      "float",
			orig:      NewListFloatMsg([]float64{1.5, 2.5, 3.5, 4.5, 5.5}),
			extra:     NewFloatMsg(99.5),
			extraList: NewListFloatMsg([]float64{88.5, 77.5}),
			wantOrig:  NewListFloatMsg([]float64{1.5, 2.5, 3.5, 4.5, 5.5}),
			wantSlice: NewListFloatMsg([]float64{2.5, 3.5}),
		},
		{
			name:      "bool",
			orig:      NewListBoolMsg([]bool{true, false, true, false, true}),
			extra:     NewBoolMsg(false),
			extraList: NewListBoolMsg([]bool{true, true}),
			wantOrig:  NewListBoolMsg([]bool{true, false, true, false, true}),
			wantSlice: NewListBoolMsg([]bool{false, true}),
		},
		{
			name:      "string",
			orig:      NewListStringMsg([]string{"a", "b", "c", "d", "e"}),
			extra:     NewStringMsg("z"),
			extraList: NewListStringMsg([]string{"x", "y"}),
			wantOrig:  NewListStringMsg([]string{"a", "b", "c", "d", "e"}),
			wantSlice: NewListStringMsg([]string{"b", "c"}),
		},
		{
			name: "untyped",
			orig: NewUntypedListMsg([]Msg{
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(1))}),
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(2))}),
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(3))}),
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(4))}),
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(5))}),
			}),
			extra: NewStructMsg([]StructField{NewStructField("id", NewIntMsg(99))}),
			extraList: NewUntypedListMsg([]Msg{
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(88))}),
			}),
			wantOrig: NewUntypedListMsg([]Msg{
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(1))}),
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(2))}),
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(3))}),
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(4))}),
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(5))}),
			}),
			wantSlice: NewUntypedListMsg([]Msg{
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(2))}),
				NewStructMsg([]StructField{NewStructField("id", NewIntMsg(3))}),
			}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sliced := ListSlice(tt.orig.List(), 1, 3)

			// Operations on the sliced list must not mutate orig or sliced.
			_ = ListAppend(sliced.List(), tt.extra)
			_ = ListPrepend(sliced.List(), tt.extra)
			_ = ListConcat(sliced.List(), tt.extraList.List())
			_ = ListConcat(tt.extraList.List(), sliced.List())

			// Operations on the original list must not mutate orig or sliced.
			_ = ListAppend(tt.orig.List(), tt.extra)
			_ = ListPrepend(tt.orig.List(), tt.extra)
			_ = ListConcat(tt.orig.List(), tt.extraList.List())
			_ = ListConcat(tt.extraList.List(), tt.orig.List())

			if !Equal(tt.orig, tt.wantOrig) {
				t.Fatalf("original list mutated: got %v, want %v", tt.orig, tt.wantOrig)
			}
			if !Equal(sliced, tt.wantSlice) {
				t.Fatalf("sliced list mutated: got %v, want %v", sliced, tt.wantSlice)
			}
		})
	}
}

func TestListAppendPreservesCompatibleTypedStorage(t *testing.T) {
	t.Parallel()

	typed := ListAppend(NewListIntMsg([]int64{1, 2}).List(), NewIntMsg(3))
	values, ok := ListAsInts(typed.List())
	if !ok || len(values) != 3 || values[2] != 3 {
		t.Fatalf("ListAppend typed result = %v, want typed [1 2 3]", typed)
	}

	mixed := ListAppend(NewListIntMsg([]int64{1}).List(), NewStringMsg("two"))
	if _, ok := ListAsUntyped(mixed.List()); !ok {
		t.Fatal("ListAppend incompatible value did not produce untyped storage")
	}
}

func TestListPrependPreservesCompatibleTypedStorage(t *testing.T) {
	t.Parallel()

	values := []int64{2, 3}
	typed := ListPrepend(NewListIntMsg(values).List(), NewIntMsg(1))
	result, ok := ListAsInts(typed.List())
	if !ok || len(result) != 3 || result[0] != 1 || result[1] != 2 || result[2] != 3 {
		t.Fatalf("ListPrepend typed result = %v, want typed [1 2 3]", typed)
	}

	values[0] = 99
	if result[1] != 2 {
		t.Fatal("ListPrepend result shares backing storage with source list")
	}

	mixed := ListPrepend(NewListIntMsg([]int64{1}).List(), NewStringMsg("zero"))
	if _, ok := ListAsUntyped(mixed.List()); !ok {
		t.Fatal("ListPrepend incompatible value did not produce untyped storage")
	}
}

func TestListConcatPreservesMatchingTypedStorage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		left  Msg
		right Msg
		want  Msg
		name  string
	}{
		{
			name:  "bool",
			left:  NewListBoolMsg([]bool{true}),
			right: NewListBoolMsg([]bool{false}),
			want:  NewListBoolMsg([]bool{true, false}),
		},
		{
			name:  "int",
			left:  NewListIntMsg([]int64{1}),
			right: NewListIntMsg([]int64{2}),
			want:  NewListIntMsg([]int64{1, 2}),
		},
		{
			name:  "float",
			left:  NewListFloatMsg([]float64{1.5}),
			right: NewListFloatMsg([]float64{2.5}),
			want:  NewListFloatMsg([]float64{1.5, 2.5}),
		},
		{
			name:  "string",
			left:  NewListStringMsg([]string{"one"}),
			right: NewListStringMsg([]string{"two"}),
			want:  NewListStringMsg([]string{"one", "two"}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			joined := ListConcat(tt.left.List(), tt.right.List())
			if _, ok := ListAsUntyped(joined.List()); ok {
				t.Fatal("ListConcat matching scalars did not preserve typed storage")
			}
			if !Equal(joined, tt.want) {
				t.Fatalf("ListConcat result = %v, want %v", joined, tt.want)
			}
		})
	}
}

func TestListConcatCopiesInputStorage(t *testing.T) {
	t.Parallel()

	leftValues := []int64{1, 2}
	rightValues := []int64{3, 4}
	joined := ListConcat(NewListIntMsg(leftValues).List(), NewListIntMsg(rightValues).List())
	result, ok := ListAsInts(joined.List())
	if !ok || len(result) != 4 || result[0] != 1 || result[3] != 4 {
		t.Fatalf("ListConcat typed result = %v, want typed [1 2 3 4]", joined)
	}

	leftValues[0] = 99
	rightValues[1] = 99
	if result[0] != 1 || result[3] != 4 {
		t.Fatal("ListConcat result shares backing storage with an input list")
	}
}

func TestListConcatFallsBackToUntypedStorage(t *testing.T) {
	t.Parallel()

	joined := ListConcat(
		NewListIntMsg([]int64{1}).List(),
		NewListStringMsg([]string{"two"}).List(),
	)
	values, ok := ListAsUntyped(joined.List())
	if !ok {
		t.Fatal("ListConcat result did not use untyped storage")
	}
	want := []Msg{NewIntMsg(1), NewStringMsg("two")}
	if len(values) != len(want) {
		t.Fatalf("ListConcat length = %d, want %d", len(values), len(want))
	}
	for i := range values {
		if !Equal(values[i], want[i]) {
			t.Fatalf("ListConcat[%d] = %v, want %v", i, values[i], want[i])
		}
	}
}

func TestListConcatMaterializesUntypedScalarStorage(t *testing.T) {
	t.Parallel()

	joined := ListConcat(
		NewUntypedListMsg([]Msg{NewIntMsg(1)}).List(),
		NewListIntMsg([]int64{2}).List(),
	)
	values, ok := ListAsInts(joined.List())
	if !ok || len(values) != 2 || values[0] != 1 || values[1] != 2 {
		t.Fatalf("ListConcat result = %v, want typed [1 2]", joined)
	}
}
