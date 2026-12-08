package dispatcher

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type orderedSender struct {
	log *[]string
}

func (o orderedSender) Send(MessageResponse) { *o.log = append(*o.log, "inner") }

func TestRecordingMessageSender(t *testing.T) {
	t.Parallel()

	t.Run("forwards to the inner sender then reports the event", func(t *testing.T) {
		t.Parallel()
		var order []string
		var events []OutputEvent
		sender := NewRecordingMessageSender(orderedSender{log: &order}, func(e OutputEvent) {
			order = append(order, "sink")
			events = append(events, e)
		})

		sender.Send(MessageResponse{Type: SimpleMessage, ChannelID: "c1", Content: "hi"})

		assert.Equal(t, []string{"inner", "sink"}, order)
		require.Len(t, events, 1)
		assert.Equal(t, OutputEvent{Kind: EventKindMessage, ChannelID: "c1", Content: "hi"}, events[0])
	})
}

func TestConsoleMessageSender(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	NewConsoleMessageSender(&buf).Send(MessageResponse{Type: SimpleMessage, ChannelID: "c1", Content: "hello"})
	assert.Equal(t, "[BOT MESSAGE -> #c1]: hello\n", buf.String())
}
