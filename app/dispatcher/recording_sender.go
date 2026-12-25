package dispatcher

// RecordingMessageSender forwards every MessageResponse to the wrapped sender, then reports its event.
type RecordingMessageSender struct {
	inner MessageSender
	sink  func(OutputEvent)
}

func NewRecordingMessageSender(inner MessageSender, sink func(OutputEvent)) *RecordingMessageSender {
	return &RecordingMessageSender{inner: inner, sink: sink}
}

func (r *RecordingMessageSender) Send(msg MessageResponse) {
	r.inner.Send(msg)
	r.sink(EventFromMessageResponse(msg))
}
