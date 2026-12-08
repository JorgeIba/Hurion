package dispatcher

import (
	"testing"

	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSafeDispatchReportsPanics(t *testing.T) {
	logger.Init()
	t.Parallel()

	t.Run("reporter receives the recovered value", func(t *testing.T) {
		t.Parallel()
		type report struct {
			source    string
			recovered any
		}
		var got []report
		d := NewDispatcher(nil, 1) // nil Session: a Reaction dispatch dereferences it and panics
		d.PanicReporter = func(source string, recovered any) { got = append(got, report{source, recovered}) }

		require.NotPanics(t, func() {
			d.safeDispatch(MessageResponse{Type: Reaction, ChannelID: "c1", ReplyTo: "m1", Reactions: []string{"x"}})
		})

		require.Len(t, got, 1)
		assert.Equal(t, "dispatcher", got[0].source)
		assert.NotNil(t, got[0].recovered)
	})

	t.Run("no reporter keeps logging only", func(t *testing.T) {
		t.Parallel()
		d := NewDispatcher(nil, 1)
		assert.NotPanics(t, func() {
			d.safeDispatch(MessageResponse{Type: Reaction, ChannelID: "c1", ReplyTo: "m1"})
		})
	})
}
