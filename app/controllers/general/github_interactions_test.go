package general

import (
	"testing"

	"github.com/JorgeIba/Hurion/app/data/mock_data"
	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/JorgeIba/Hurion/app/services"
	"github.com/JorgeIba/Hurion/app/services/mock_services"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

// privateResponder records private replies and edits of a deferred private reply.
type privateResponder struct {
	dispatcher.InteractionResponder
	deferred bool
	messages []string
}

func (r *privateResponder) RespondPrivately(_ *discordgo.Interaction, message string) error {
	r.messages = append(r.messages, message)
	return nil
}

func (r *privateResponder) Respond(_ *discordgo.Interaction, response *discordgo.InteractionResponse) error {
	r.deferred = response.Type == discordgo.InteractionResponseDeferredChannelMessageWithSource &&
		response.Data.Flags == discordgo.MessageFlagsEphemeral
	return nil
}

func (r *privateResponder) EditResponse(_ *discordgo.Interaction, edit *discordgo.WebhookEdit) (*discordgo.Message, error) {
	if r.deferred && edit.AllowedMentions != nil && len(edit.AllowedMentions.Parse) == 0 {
		r.messages = append(r.messages, *edit.Content)
	}
	return nil, nil
}

func githubEvent(subcommand string, options ...*discordgo.ApplicationCommandInteractionDataOption) *discordgo.InteractionCreate {
	return &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		Type: discordgo.InteractionApplicationCommand, GuildID: "guild",
		Member: &discordgo.Member{User: &discordgo.User{ID: "me"}},
		Data: discordgo.ApplicationCommandInteractionData{Name: "github", Options: []*discordgo.ApplicationCommandInteractionDataOption{
			{Name: subcommand, Type: discordgo.ApplicationCommandOptionSubCommand, Options: options},
		}},
	}}
}

func TestGitHubInteractions(t *testing.T) {
	t.Parallel()
	login := &discordgo.ApplicationCommandInteractionDataOption{Name: "login", Type: discordgo.ApplicationCommandOptionString, Value: "Alice"}
	other := &discordgo.ApplicationCommandInteractionDataOption{Name: "user", Type: discordgo.ApplicationCommandOptionUser, Value: "other"}

	tests := []struct {
		name   string
		event  *discordgo.InteractionCreate
		handle func(*GitHubInteractionController, *discordgo.InteractionCreate)
		setup  func(*mock_data.MockDataStore, *mock_services.MockAuthorizer)
		want   string
		direct bool // replies without deferring
	}{
		{
			name:   "link yourself",
			event:  githubEvent("link", login),
			handle: (*GitHubInteractionController).HandleLinkInteraction,
			setup: func(store *mock_data.MockDataStore, _ *mock_services.MockAuthorizer) {
				store.EXPECT().LinkGitHubIdentity("alice", "me", false).Return(nil)
			},
			want: "Linked GitHub login `Alice`. PR review requests will ping you.",
		},
		{
			name:   "a non-admin cannot link another user",
			event:  githubEvent("link", login, other),
			handle: (*GitHubInteractionController).HandleLinkInteraction,
			setup: func(_ *mock_data.MockDataStore, auth *mock_services.MockAuthorizer) {
				auth.EXPECT().CanManageGitHubIdentities(services.UserActor("me")).Return(false, nil)
			},
			want: "Only admins can link or unlink another user.",
		},
		{
			name:   "an invalid login shows the rule",
			event:  githubEvent("link", &discordgo.ApplicationCommandInteractionDataOption{Name: "login", Type: discordgo.ApplicationCommandOptionString, Value: "-x"}),
			handle: (*GitHubInteractionController).HandleLinkInteraction,
			setup:  func(*mock_data.MockDataStore, *mock_services.MockAuthorizer) {},
			want:   "A GitHub login has 1-39 letters, digits or hyphens, and cannot start with a hyphen.",
		},
		{
			name:   "an admin unlinks another user",
			event:  githubEvent("unlink", other),
			handle: (*GitHubInteractionController).HandleUnlinkInteraction,
			setup: func(store *mock_data.MockDataStore, auth *mock_services.MockAuthorizer) {
				auth.EXPECT().CanManageGitHubIdentities(services.UserActor("me")).Return(true, nil)
				store.EXPECT().UnlinkGitHubIdentity("other").Return(true, nil)
			},
			want: "Unlinked the GitHub login of <@other>.",
		},
		{
			name:   "whoami shows the linked login",
			event:  githubEvent("whoami"),
			handle: (*GitHubInteractionController).HandleWhoamiInteraction,
			setup: func(store *mock_data.MockDataStore, _ *mock_services.MockAuthorizer) {
				store.EXPECT().GetGitHubIdentities().Return(map[string]string{"alice": "me"}, nil)
			},
			want:   "Your GitHub login is `alice`.",
			direct: true,
		},
		{
			name:   "whoami without a link",
			event:  githubEvent("whoami"),
			handle: (*GitHubInteractionController).HandleWhoamiInteraction,
			setup: func(store *mock_data.MockDataStore, _ *mock_services.MockAuthorizer) {
				store.EXPECT().GetGitHubIdentities().Return(map[string]string{}, nil)
			},
			want:   "You have not linked a GitHub login. Use `/github link`.",
			direct: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			store := mock_data.NewMockDataStore(ctrl)
			auth := mock_services.NewMockAuthorizer(ctrl)
			tt.setup(store, auth)
			responder := &privateResponder{}

			tt.handle(NewGitHubInteractionController(services.NewServices(store, auth), responder), tt.event)

			assert.Equal(t, []string{tt.want}, responder.messages)
			assert.Equal(t, !tt.direct, responder.deferred, "link and unlink defer privately first")
		})
	}
}
