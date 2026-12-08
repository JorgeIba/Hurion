package dispatcher

// EventSink receives the event produced for every message a sender handled.
type EventSink func(OutputEvent)

// RecordingMessageSender forwards every MessageResponse to the wrapped sender, then reports its event.
type RecordingMessageSender struct {
	inner MessageSender
	sink  EventSink
}

func NewRecordingMessageSender(inner MessageSender, sink EventSink) *RecordingMessageSender {
	return &RecordingMessageSender{inner: inner, sink: sink}
}

func (r *RecordingMessageSender) Send(msg MessageResponse) {
	if r.inner != nil {
		r.inner.Send(msg)
	}
	if r.sink != nil {
		r.sink(EventFromMessageResponse(msg))
	}
}
