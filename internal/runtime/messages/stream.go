package messages

const (
	streamOpenTag  = "Open"
	streamDataTag  = "Data"
	streamCloseTag = "Close"

	maybeSomeTag = "Some"
	maybeNoneTag = "None"
)

// NewStreamOpenMsg creates the opening event for a stream batch with an unknown size hint (None).
func NewStreamOpenMsg() UnionMsg {
	return NewUnionMsg(streamOpenTag, NewUnionMsg(maybeNoneTag, nil))
}

// NewStreamOpenWithSizeHintMsg creates the opening event for a stream batch
// carrying an advisory size hint (Some(size)).
func NewStreamOpenWithSizeHintMsg(size int64) UnionMsg {
	return NewUnionMsg(streamOpenTag, NewUnionMsg(maybeSomeTag, NewIntMsg(size)))
}

// NewStreamDataMsg creates a stream event carrying data.
func NewStreamDataMsg(data Msg) UnionMsg {
	return NewUnionMsg(streamDataTag, data)
}

// NewStreamCloseMsg creates the closing event for a stream batch.
func NewStreamCloseMsg() UnionMsg {
	return NewUnionMsg(streamCloseTag, nil)
}

// IsStreamOpen reports whether msg is an opening stream event.
func IsStreamOpen(msg Msg) bool {
	return hasStreamTag(msg, streamOpenTag)
}

// IsStreamData reports whether msg is a data-carrying stream event.
func IsStreamData(msg Msg) bool {
	return hasStreamTag(msg, streamDataTag)
}

// IsStreamClose reports whether msg is a closing stream event.
func IsStreamClose(msg Msg) bool {
	return hasStreamTag(msg, streamCloseTag)
}

// StreamDataValue returns the payload of a data-carrying stream event.
// It panics when msg is not a valid internal stream data event.
//
//nolint:ireturn // Stream payloads are Msg values by runtime contract.
func StreamDataValue(msg Msg) Msg {
	unionMsg, ok := AsUnion(msg)
	if !ok || unionMsg.Tag() != streamDataTag || unionMsg.Data() == nil {
		panic("messages: expected stream Data event with payload")
	}
	return unionMsg.Data()
}

// StreamOpenSizeHint returns the advisory size hint carried by an Open stream event.
// It returns (size, true) when the Open payload is maybe<int>::Some(size),
// and (0, false) for None or any non-hinted message.
func StreamOpenSizeHint(msg Msg) (int64, bool) {
	unionMsg, isUnion := AsUnion(msg)
	if !isUnion || unionMsg.Tag() != streamOpenTag || unionMsg.Data() == nil {
		return 0, false
	}
	hintMsg, isMaybe := AsUnion(unionMsg.Data())
	if !isMaybe || hintMsg.Tag() != maybeSomeTag || hintMsg.Data() == nil {
		return 0, false
	}
	intMsg, isInt := hintMsg.Data().(IntMsg)
	if !isInt {
		return 0, false
	}
	return intMsg.Int(), true
}

func hasStreamTag(msg Msg, tag string) bool {
	unionMsg, ok := AsUnion(msg)
	return ok && unionMsg.Tag() == tag
}
