package messages

import "testing"

func TestStringAtUsesRuneIndicesAndNegativeIndexes(t *testing.T) {
	t.Parallel()

	value := NewStringMsg("AЖ中😀Z")
	item, found := StringAt(value, -2)
	if !found || item.Str() != "😀" {
		t.Fatalf("StringAt(-2) = (%q, %t), want (😀, true)", item.Str(), found)
	}

	_, found = StringAt(value, 5)
	if found {
		t.Fatal("StringAt(5) found = true, want false")
	}
}

func TestStringSliceUsesRuneIndicesAndNormalizedBounds(t *testing.T) {
	t.Parallel()

	if got, want := StringSlice(NewStringMsg("AЖ中😀Z"), 1, 4).Str(), "Ж中😀"; got != want {
		t.Fatalf("StringSlice rune result = %q, want %q", got, want)
	}
	if got := StringSlice(NewStringMsg("abcdef"), 5, 2).Str(); got != "" {
		t.Fatalf("StringSlice reversed result = %q, want empty", got)
	}
}

func TestStringLenCountsCodePoints(t *testing.T) {
	t.Parallel()

	tests := []struct {
		value Msg
		name  string
		want  int
	}{
		{name: "empty", value: NewStringMsg(""), want: 0},
		{name: "ascii", value: NewStringMsg("hello"), want: 5},
		{name: "multibyte", value: NewStringMsg("AЖ中😀Z"), want: 5},
		{name: "combining mark", value: NewStringMsg("e\u0301"), want: 2},
		{name: "invalid byte counts once", value: NewStringMsg("a\xffb"), want: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := StringLen(tt.value); got != tt.want {
				t.Fatalf("StringLen(%q) = %d, want %d", tt.value.Str(), got, tt.want)
			}
		})
	}
}

func TestStringSplitUsesTypedStorage(t *testing.T) {
	t.Parallel()

	result := StringSplit(NewStringMsg("one,two"), NewStringMsg(","))
	values, ok := ListAsStrings(result.List())
	if !ok || len(values) != 2 || values[0] != "one" || values[1] != "two" {
		t.Fatalf("StringSplit result = %v, want typed [one two]", result)
	}
}
