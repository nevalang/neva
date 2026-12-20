package funcs

import (
	"context"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// TestImageNewSendsOneErrorForOutOfBoundsStream checks that a stream with
// several negative pixels yields exactly one `err` and no `img`.
func TestImageNewSendsOneErrorForOutOfBoundsStream(t *testing.T) {
	t.Parallel()

	errs, imgs := runImageNew(t, newTestPixel(-1, 0), newTestPixel(0, -2), newTestPixel(0, 0))
	if errs != 1 || imgs != 0 {
		t.Fatalf("got %d err and %d img, want 1 err and 0 img", errs, imgs)
	}
}

// TestImageNewSendsOneImageForValidStream checks that a valid stream yields
// exactly one `img` and no `err`.
func TestImageNewSendsOneImageForValidStream(t *testing.T) {
	t.Parallel()

	errs, imgs := runImageNew(t, newTestPixel(0, 0), newTestPixel(1, 1))
	if errs != 0 || imgs != 1 {
		t.Fatalf("got %d err and %d img, want 0 err and 1 img", errs, imgs)
	}
}

// runImageNew sends one pixel stream to image.New and counts its outputs.
func runImageNew(t *testing.T, pixels ...messages.StructMsg) (int, int) {
	t.Helper()

	rio, inputs, outputs := newIO([]string{"pixels"}, []string{"img", "err"})
	handler, err := (imageNew{}).Create(rio, nil)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { handler(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	var errs, imgs int
	go func() {
		inputs["pixels"] <- runtime.OrderedMsg{Msg: messages.NewStreamOpenMsg()}
		for _, pixel := range pixels {
			inputs["pixels"] <- runtime.OrderedMsg{Msg: messages.NewStreamDataMsg(pixel)}
		}
		inputs["pixels"] <- runtime.OrderedMsg{Msg: messages.NewStreamCloseMsg()}
	}()

	for {
		select {
		case <-outputs["err"]:
			errs++
		case <-outputs["img"]:
			imgs++
		case <-time.After(100 * time.Millisecond):
			return errs, imgs
		}
	}
}

// newTestPixel builds an opaque black image.Pixel message at x, y.
func newTestPixel(x, y int64) messages.StructMsg {
	color := messages.NewStructMsg([]messages.StructField{
		messages.NewStructField("r", messages.NewIntMsg(0)),
		messages.NewStructField("g", messages.NewIntMsg(0)),
		messages.NewStructField("b", messages.NewIntMsg(0)),
		messages.NewStructField("a", messages.NewIntMsg(255)),
	})
	return messages.NewStructMsg([]messages.StructField{
		messages.NewStructField("x", messages.NewIntMsg(x)),
		messages.NewStructField("y", messages.NewIntMsg(y)),
		messages.NewStructField("color", color),
	})
}
