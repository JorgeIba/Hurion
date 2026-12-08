package bot

import (
	"testing"

	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandlersReportRecoveredPanics(t *testing.T) {
	logger.Init()
	t.Parallel()

	type report struct {
		source    string
		recovered any
	}

	tests := []struct {
		name       string
		handle     func(*Bot)
		wantSource string
	}{
		{
			name:       "message event",
			handle:     func(b *Bot) { b.HandleMessageEvent(&discordgo.MessageCreate{}) }, // nil Message panics
			wantSource: "message event",
		},
		{
			name:       "reaction event",
			handle:     func(b *Bot) { b.HandleReactionEvent(&discordgo.MessageReactionAdd{}) }, // nil MessageReaction panics
			wantSource: "reaction event",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got []report
			b := NewBot(nil, loggingProvider{}, nil, nil, BotConfig{
				GuildID:       "guild",
				PanicReporter: func(source string, recovered any) { got = append(got, report{source, recovered}) },
			})

			require.NotPanics(t, func() { tt.handle(b) })

			require.Len(t, got, 1)
			assert.Equal(t, tt.wantSource, got[0].source)
			assert.NotNil(t, got[0].recovered)
		})
	}
}

func TestHandlersWithoutReporterStillRecover(t *testing.T) {
	logger.Init()
	t.Parallel()

	b := NewBot(nil, loggingProvider{}, nil, nil, BotConfig{GuildID: "guild"})
	assert.NotPanics(t, func() { b.HandleMessageEvent(&discordgo.MessageCreate{}) })
}
