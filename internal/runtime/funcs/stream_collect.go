package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// streamBatch is the storage a native stream collector fills between Open and
// Close. collectStream owns the frame protocol; implementations own only storage.
type streamBatch interface {
	// start replaces the storage with a new empty batch preallocated for capacity items.
	start(capacity int)
	// add stores the payload of one Data frame.
	add(data messages.Msg)
	// publish hands the batch off as a message and reports how many items it
	// held; the batch must not touch the storage again.
	publish() (messages.Msg, int)
}

// maxStreamPreallocHint caps advisory size hints from stream Open frames so a
// manually constructed or faulty hint cannot trigger excessive preallocation.
const maxStreamPreallocHint = 1 << 20

// clampStreamHint converts an advisory int64 size hint into a safe non-negative
// preallocation capacity bounded by maxStreamPreallocHint.
func clampStreamHint(hint int64) int {
	if hint <= 0 {
		return 0
	}
	if hint > maxStreamPreallocHint {
		return maxStreamPreallocHint
	}
	return int(hint)
}

// streamOpenHintCapacity extracts a clamped preallocation capacity from an Open
// frame, returning 0 when no hint is present.
func streamOpenHintCapacity(msg messages.Msg) int {
	hint, ok := messages.StreamOpenSizeHint(msg)
	if !ok {
		return 0
	}
	return clampStreamHint(hint)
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
	// hasHint and hintCapacity record an advisory capacity from the current
	// batch's Open frame; when absent, adaptiveCapacity is used instead.
	hasHint := false
	hintCapacity := 0
	// adaptiveCapacity preallocates the next unhinted batch from the sizes of
	// the last two published batches. Their minimum avoids repeated growth when
	// batches keep one size, yet never reserves more than the smaller recent
	// batch, so one large batch among small ones cannot inflate every following
	// allocation.
	adaptiveCapacity := 0
	lastSize := 0

	for {
		msg, ok := dataIn.Receive(ctx)
		if !ok {
			return
		}

		switch {
		case messages.IsStreamOpen(msg.Msg):
			started = false
			if hint, ok := messages.StreamOpenSizeHint(msg.Msg); ok {
				hasHint = true
				hintCapacity = clampStreamHint(hint)
			} else {
				hasHint = false
				hintCapacity = 0
			}
		case messages.IsStreamData(msg.Msg):
			if !started {
				initialCap := adaptiveCapacity
				if hasHint {
					initialCap = hintCapacity
				}
				batch.start(initialCap)
				started = true
			}
			batch.add(messages.StreamDataValue(msg.Msg))
		case messages.IsStreamClose(msg.Msg):
			if !started {
				batch.start(0)
			}
			started = false
			hasHint = false
			hintCapacity = 0
			res, size := batch.publish()
			adaptiveCapacity = min(lastSize, size)
			lastSize = size
			// The Close frame is the cause of the published collection: it
			// triggers publication, and its trace leads back to the producer
			// of the stream. Data frames are left out so that a trace through
			// an N-item collection does not fan out into N branches.
			if !resOut.Send(ctx, res, msg) {
				return
			}
		}
	}
}
