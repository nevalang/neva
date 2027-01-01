package funcs

import (
	"context"
	"strconv"
	"testing"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// BenchmarkListSliceHotpath measures list slicing with fixed bounds.
func BenchmarkListSliceHotpath(b *testing.B) {
	runtimeIO, dataIn, fromIn, toIn, resultOutput := benchNewListSliceRuntimeIO()
	var zeroConfig messages.Msg
	handler, err := listSlice{}.Create(runtimeIO, zeroConfig)
	if err != nil {
		b.Fatalf("Create returned error: %v", err)
	}

	cancel, done := startHandler(context.Background(), handler)
	defer func() {
		cancel()
		<-done
	}()

	data := messages.NewListIntMsg([]int64{1, 2, 3, 4})
	from := messages.NewIntMsg(1)
	to := messages.NewIntMsg(3)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		dataIn <- runtime.OrderedMsg{Msg: data}
		fromIn <- runtime.OrderedMsg{Msg: from}
		toIn <- runtime.OrderedMsg{Msg: to}
		<-resultOutput
	}
}

// BenchmarkListSliceHotpathSizes measures list slicing through the runtime
// handler across small and large int lists.
func BenchmarkListSliceHotpathSizes(b *testing.B) {
	for _, size := range []int{16, 1024} {
		b.Run("int_n="+strconv.Itoa(size), func(b *testing.B) {
			runtimeIO, dataIn, fromIn, toIn, resultOutput := benchNewListSliceRuntimeIO()
			var zeroConfig messages.Msg
			handler, err := listSlice{}.Create(runtimeIO, zeroConfig)
			if err != nil {
				b.Fatalf("Create returned error: %v", err)
			}

			cancel, done := startHandler(context.Background(), handler)
			defer func() {
				cancel()
				<-done
			}()

			items := make([]int64, size)
			for i := range items {
				items[i] = int64(i)
			}
			data := messages.NewListIntMsg(items)
			from := messages.NewIntMsg(int64(size / 8))
			to := messages.NewIntMsg(int64(size - size/8))

			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				dataIn <- runtime.OrderedMsg{Msg: data}
				fromIn <- runtime.OrderedMsg{Msg: from}
				toIn <- runtime.OrderedMsg{Msg: to}
				<-resultOutput
			}
		})
	}
}
