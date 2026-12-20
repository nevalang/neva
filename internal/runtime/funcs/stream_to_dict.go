package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type streamToDict struct{}

func (streamToDict) Create(
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	io runtime.IO,
	_ messages.Msg,
) (func(ctx context.Context), error) {
	dataIn, err := io.In.Single("data")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	resOut, err := io.Out.Single("res")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	return func(ctx context.Context) {
		collectStream(ctx, dataIn, resOut, &dictBatch{})
	}, nil
}

// dictBatch collects DictEntry payloads by key for dicts.FromStream.
type dictBatch struct {
	entries map[string]messages.Msg
}

// start allocates fresh storage, since the previous dictionary may still be in use.
func (b *dictBatch) start(capacity int) {
	b.entries = make(map[string]messages.Msg, capacity)
}

// add stores one DictEntry payload in the current batch.
func (b *dictBatch) add(data messages.Msg) {
	entry := data.Struct()
	key := messages.StructGetField(entry, "key").Str()
	// Duplicate key policy: last message for the key wins.
	b.entries[key] = messages.StructGetField(entry, "value")
}

// publish converts the batch with NewDictMsg and releases the storage to it.
//
//nolint:ireturn // The collected dictionary is published as a runtime message.
func (b *dictBatch) publish() (messages.Msg, int) {
	entries := b.entries
	b.entries = nil
	return messages.NewDictMsg(entries), len(entries)
}
