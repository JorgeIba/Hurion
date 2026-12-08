package dispatcher

import (
	"testing"

	"github.com/JorgeIba/Hurion/app/common"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
)

func TestEventFromMessageResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		msg  MessageResponse
		want OutputEvent
	}{
		{
			name: "simple message",
			msg:  MessageResponse{Type: SimpleMessage, ChannelID: "c1", Content: "hi"},
			want: OutputEvent{Kind: EventKindMessage, ChannelID: "c1", Content: "hi"},
		},
		{
			name: "reply carries target",
			msg:  MessageResponse{Type: ReplyMessage, ChannelID: "c1", ReplyTo: "m1", Content: "hey"},
			want: OutputEvent{Kind: EventKindReply, ChannelID: "c1", Target: "m1", Content: "hey"},
		},
		{
			name: "embed with fields and footer",
			msg: MessageResponse{Type: EmbedMessage, ChannelID: "c1", Embed: &discordgo.MessageEmbed{
				Title: "T", Description: "D",
				Fields: []*discordgo.MessageEmbedField{{Name: "n", Value: "v"}, nil},
				Footer: &discordgo.MessageEmbedFooter{Text: "F"},
			}},
			want: OutputEvent{Kind: EventKindEmbed, ChannelID: "c1", Embeds: []EventEmbed{{
				Title: "T", Description: "D", Footer: "F", Fields: []EventEmbedField{{Name: "n", Value: "v"}},
			}}},
		},
		{
			name: "embed then embeds keep order and skip nil",
			msg: MessageResponse{Type: PaginationEmbed, ChannelID: "c1",
				Embed:  &discordgo.MessageEmbed{Title: "first"},
				Embeds: []*discordgo.MessageEmbed{{Title: "second"}, nil, {Title: "third"}}},
			want: OutputEvent{Kind: EventKindPagination, ChannelID: "c1",
				Embeds: []EventEmbed{{Title: "first"}, {Title: "second"}, {Title: "third"}}},
		},
		{
			name: "reaction added and removed",
			msg: MessageResponse{Type: Reaction, ChannelID: "c1", ReplyTo: "m1",
				Reactions: []string{"A"}, ClearSpecificReactions: []string{"B", "C"}},
			want: OutputEvent{Kind: EventKindReaction, ChannelID: "c1", Target: "m1",
				Reactions: []string{"A"}, Removed: []string{"B", "C"}},
		},
		{
			name: "file names",
			msg: MessageResponse{Type: FileMessage, ChannelID: "c1", Content: "x",
				Files: []*discordgo.File{{Name: "a.png"}, nil, {Name: "b.png"}}},
			want: OutputEvent{Kind: EventKindFile, ChannelID: "c1", Content: "x", Files: []string{"a.png", "b.png"}},
		},
		{
			name: "confirmation folds thumbs into its single event",
			msg: MessageResponse{Type: ConfirmationMessage, ChannelID: "c1", ReplyTo: "m1", Content: "sure?",
				ConfirmationArgs: []string{"remove", "1"}},
			want: OutputEvent{Kind: EventKindConfirmation, ChannelID: "c1", Target: "m1", Content: "sure?",
				ConfirmationArgs: []string{"remove", "1"},
				Reactions:        []string{common.REACTION_THUMBS_UP, common.REACTION_THUMBS_DOWN}},
		},
		{
			name: "components are flattened",
			msg: MessageResponse{Type: SimpleMessage, ChannelID: "c1", Components: []discordgo.MessageComponent{
				discordgo.ActionsRow{Components: []discordgo.MessageComponent{
					discordgo.Button{Label: "Go", CustomID: "go"},
					discordgo.Button{Label: "Off", CustomID: "off", Disabled: true},
					discordgo.SelectMenu{Placeholder: "pick", CustomID: "sel"},
				}},
			}},
			want: OutputEvent{Kind: EventKindMessage, ChannelID: "c1", Components: []EventComponent{
				{Type: "button", Label: "Go", CustomID: "go"},
				{Type: "button", Label: "Off", CustomID: "off", Disabled: true},
				{Type: "select", Label: "pick", CustomID: "sel"},
			}},
		},
		{
			name: "unknown type",
			msg:  MessageResponse{Type: MessageType(99)},
			want: OutputEvent{Kind: EventKindUnknown},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, EventFromMessageResponse(tt.msg))
		})
	}
}

func TestEventFromMessageResponseDoesNotAliasInput(t *testing.T) {
	t.Parallel()

	reactions := []string{"A"}
	ev := EventFromMessageResponse(MessageResponse{Type: Reaction, Reactions: reactions})
	reactions[0] = "mutated"
	assert.Equal(t, []string{"A"}, ev.Reactions)
}

func TestOutputEventText(t *testing.T) {
	t.Parallel()

	ev := OutputEvent{
		Kind:    EventKindFile,
		Content: "content",
		Embeds: []EventEmbed{{
			Title: "title", Description: "desc", Footer: "foot",
			Fields: []EventEmbedField{{Name: "fn", Value: "fv"}},
		}},
		Components: []EventComponent{{Type: "button", Label: "btn"}},
		Files:      []string{"scores.png"},
	}
	assert.Equal(t, "content\ntitle\ndesc\nfn\nfv\nfoot\nbtn\nscores.png", ev.Text())
	assert.Equal(t, "", OutputEvent{Kind: EventKindMessage}.Text())
}

func TestEventKindsCoverEveryMessageType(t *testing.T) {
	t.Parallel()

	kinds := EventKinds()
	for mt := SimpleMessage; mt <= ConfirmationMessage; mt++ {
		assert.Contains(t, kinds, eventKind(mt))
	}
	assert.NotContains(t, kinds, EventKindUnknown)
}
