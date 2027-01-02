package messages

import "testing"

func TestStreamMessageProtocol(t *testing.T) {
	t.Parallel()

	data := NewIntMsg(42)
	open := NewStreamOpenMsg()
	item := NewStreamDataMsg(data)
	closeMsg := NewStreamCloseMsg()

	if !IsStreamOpen(open) || IsStreamData(open) || IsStreamClose(open) {
		t.Fatal("Open event was classified incorrectly")
	}
	if IsStreamOpen(item) || !IsStreamData(item) || IsStreamClose(item) {
		t.Fatal("Data event was classified incorrectly")
	}
	if IsStreamOpen(closeMsg) || IsStreamData(closeMsg) || !IsStreamClose(closeMsg) {
		t.Fatal("Close event was classified incorrectly")
	}
	if got := StreamDataValue(item); !Equal(got, data) {
		t.Fatalf("StreamDataValue() = %v, want %v", got, data)
	}
}

func TestStreamOpenSizeHint(t *testing.T) {
	t.Parallel()

	open := NewStreamOpenMsg()
	if hint, ok := StreamOpenSizeHint(open); ok || hint != 0 {
		t.Fatalf("StreamOpenSizeHint(Open(None)) = (%d, %v), want (0, false)", hint, ok)
	}

	hinted := NewStreamOpenWithSizeHintMsg(128)
	if !IsStreamOpen(hinted) || IsStreamData(hinted) || IsStreamClose(hinted) {
		t.Fatal("Open(Some) event was classified incorrectly")
	}
	if hint, ok := StreamOpenSizeHint(hinted); !ok || hint != 128 {
		t.Fatalf("StreamOpenSizeHint(Open(Some(128))) = (%d, %v), want (128, true)", hint, ok)
	}

	emptyHinted := NewStreamOpenWithSizeHintMsg(0)
	if hint, ok := StreamOpenSizeHint(emptyHinted); !ok || hint != 0 {
		t.Fatalf("StreamOpenSizeHint(Open(Some(0))) = (%d, %v), want (0, true)", hint, ok)
	}
}

func TestStreamDataValuePanicsForNonData(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("StreamDataValue did not panic")
		}
	}()

	StreamDataValue(NewStreamCloseMsg())
}
