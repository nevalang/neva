package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// streamBatch is the storage a native stream collector fills between Open and
// Close. collectStream owns the frame protocol; implementations own only storage.
type streamBatch interface {
	// start replaces the storage with a new empty batch.
	start()
	// add stores the payload of one Data frame.
	add(data messages.Msg)
	// publish hands the batch off as a message; the batch must not touch it again.
	publish() messages.Msg
}

// collectStream materializes every Open, Data*, Close batch of dataIn into one
// res message. Every batch starts with new storage because a published list or
// dict may retain it. Data without a preceding Open starts a new batch, and
// Open discards an unfinished batch.
func collectStream(
	ctx context.Context,
	dataIn runtime.SingleInport,
	resOut runtime.SingleOutport,
	batch streamBatch,
) {
	// started reports whether batch holds storage that has not been published.
	// Storage is allocated on the first Data or Close, never on Open, so the
	// usual Close, Open sequence allocates once per batch.
	started := false

	for {
		msg, ok := dataIn.Receive(ctx)
		if !ok {
			return
		}

		switch {
		case messages.IsStreamOpen(msg.Msg):
			started = false
		case messages.IsStreamData(msg.Msg):
			if !started {
				batch.start()
				started = true
			}
			batch.add(messages.StreamDataValue(msg.Msg))
		case messages.IsStreamClose(msg.Msg):
			if !started {
				batch.start()
			}
			started = false
			if !resOut.Send(ctx, batch.publish()) {
				return
			}
		}
	}
}
