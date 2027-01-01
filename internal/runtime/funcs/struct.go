package funcs

import (
	"context"
	"errors"
	"sync"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type structBuilder struct{}

func (s structBuilder) Create(
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	io runtime.IO,
	_ messages.Msg,
) (func(ctx context.Context), error) {
	if len(io.In.Ports()) == 0 {
		return nil, errors.New("cannot create struct builder without inports")
	}

	inports := make(map[string]runtime.SingleInport, len(io.In.Ports()))
	for inportName, inportSlots := range io.In.Ports() {
		if inportSlots.Single() == nil {
			return nil, errors.New("non-single port found: " + inportName)
		}
		inports[inportName] = *inportSlots.Single()
	}

	outport, err := io.Out.Single("res")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	return s.Handle(inports, outport), nil
}

func (structBuilder) Handle(
	inports map[string]runtime.SingleInport,
	outport runtime.SingleOutport,
) func(ctx context.Context) {
	return func(ctx context.Context) {
		for {
			fields, causes, ok := receiveStructFields(ctx, inports)
			if !ok {
				return
			}

			if !outport.Send(ctx, messages.NewStructMsg(fields), causes...) {
				return
			}
		}
	}
}

func receiveStructFields(
	ctx context.Context,
	inports map[string]runtime.SingleInport,
) ([]messages.StructField, []runtime.OrderedMsg, bool) {
	fields := make([]messages.StructField, 0, len(inports))
	causes := make([]runtime.OrderedMsg, 0, len(inports))
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	var mu sync.Mutex
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	var wg sync.WaitGroup
	for inportName, inportChan := range inports {
		wg.Go(func() {
			ordered, ok := inportChan.Receive(ctx)
			if !ok {
				return
			}
			mu.Lock()
			fields = append(fields, messages.NewStructField(inportName, ordered.Msg))
			causes = append(causes, ordered)
			mu.Unlock()
		})
	}

	wg.Wait()
	// On context cancellation some receivers return early without appending;
	// never emit a partial struct.
	return fields, causes, len(fields) == len(inports)
}
