package funcs

import (
	"context"
	"fmt"
	"image"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type imageNew struct{}

//nolint:cyclop,gocognit,gocyclo // Stream framing, image accumulation, and error forwarding share one lifecycle.
func (imageNew) Create(runtimeIO runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	pixelsIn, err := runtimeIO.In.Single("pixels")
	if err != nil {
		return nil, fmt.Errorf("get pixels inport: %w", err)
	}

	imgOut, err := runtimeIO.Out.Single("img")
	if err != nil {
		return nil, fmt.Errorf("get img outport: %w", err)
	}

	errOut, err := runtimeIO.Out.Single("err")
	if err != nil {
		return nil, fmt.Errorf("get err outport: %w", err)
	}

	return func(ctx context.Context) {
		for {
			openMsg, ok := waitStreamOpen(ctx, pixelsIn)
			if !ok {
				return
			}

			pixels := make(map[pixelMsg]struct{}, streamOpenHintCapacity(openMsg.Msg))
			var (
				width  int64
				height int64
				// outOfBounds is the first negative pixel; the stream is still
				// drained to Close so one stream yields exactly one err or img.
				outOfBounds *runtime.OrderedMsg
				closeMsg    runtime.OrderedMsg
			)

		stream:
			for {
				msg, ok := pixelsIn.Receive(ctx)
				if !ok {
					return
				}

				if messages.IsStreamClose(msg.Msg) {
					closeMsg = msg
					break stream
				}
				if !messages.IsStreamData(msg.Msg) || outOfBounds != nil {
					continue
				}

				var pix pixelMsg
				pix.decode(messages.StreamDataValue(msg.Msg))
				if pix.x < 0 || pix.y < 0 {
					outOfBounds = &msg
					continue
				}
				if pix.x >= width {
					width = pix.x + 1
				}
				if pix.y >= height {
					height = pix.y + 1
				}
				pixels[pix] = struct{}{}
			}

			if outOfBounds != nil {
				if !errOut.Send(ctx, errFromString("image.New: Pixel out of bounds"), *outOfBounds) {
					return
				}
				continue
			}

			img := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))
			for pix := range pixels {
				img.Set(int(pix.x), int(pix.y), pix.color.color())
			}

			if !imgOut.Send(ctx, messages.NewStructMsg([]messages.StructField{
				messages.NewStructField("pixels", messages.NewBytesMsg(img.Pix)),
				messages.NewStructField("width", messages.NewIntMsg(int64(img.Rect.Dx()))),
				messages.NewStructField("height", messages.NewIntMsg(int64(img.Rect.Dy()))),
			}), closeMsg) {
				return
			}
		}
	}, nil
}
