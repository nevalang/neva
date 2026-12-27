package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type streamToList struct{}

func (s streamToList) Create(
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
		collectStream(ctx, dataIn, resOut, &listBatch{})
	}, nil
}

// listBatch collects Data payloads in arrival order for lists.FromStream.
type listBatch struct {
	values []messages.Msg
}

// start allocates fresh storage, since the previous list may still be in use.
func (b *listBatch) start(capacity int) {
	b.values = make([]messages.Msg, 0, capacity)
}

// add appends one Data payload to the current batch.
func (b *listBatch) add(data messages.Msg) {
	b.values = append(b.values, data)
}

// publish converts the batch with NewListMsg and releases the storage to it.
//
//nolint:ireturn // The collected list is published as a runtime message.
func (b *listBatch) publish() (messages.Msg, int) {
	values := b.values
	b.values = nil
	return messages.NewListMsg(values), len(values)
}
