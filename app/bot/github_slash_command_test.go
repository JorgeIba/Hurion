package bot

import (
	"testing"

	"github.com/JorgeIba/Hurion/app/bot/discordcommands"
	"github.com/JorgeIba/Hurion/app/context"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
)

type githubCommandProbe struct{ calls []string }

func (p *githubCommandProbe) HandleLinkInteraction(*discordgo.InteractionCreate) {
	p.calls = append(p.calls, "link")
}
func (p *githubCommandProbe) HandleUnlinkInteraction(*discordgo.InteractionCreate) {
	p.calls = append(p.calls, "unlink")
}
func (p *githubCommandProbe) HandleWhoamiInteraction(*discordgo.InteractionCreate) {
	p.calls = append(p.calls, "whoami")
}

func TestGitHubSlashCommandDefinition(t *testing.T) {
	t.Parallel()
	command := discordcommands.GitHubSlashCommand()
	assert.Equal(t, "github", command.Name)
	if assert.Len(t, command.Options, 3) {
		link, unlink, whoami := command.Options[0], command.Options[1], command.Options[2]
		assert.Equal(t, "link", link.Name)
		if assert.Len(t, link.Options, 2) {
			assert.Equal(t, "login", link.Options[0].Name)
			assert.True(t, link.Options[0].Required)
			assert.Equal(t, discordgo.ApplicationCommandOptionUser, link.Options[1].Type)
			assert.False(t, link.Options[1].Required)
		}
		assert.Equal(t, "unlink", unlink.Name)
		if assert.Len(t, unlink.Options, 1) {
			assert.Equal(t, discordgo.ApplicationCommandOptionUser, unlink.Options[0].Type)
		}
		assert.Equal(t, "whoami", whoami.Name)
		assert.Empty(t, whoami.Options)
	}
}

func TestGitHubSlashCommandRouting(t *testing.T) {
	t.Parallel()
	for _, subcommand := range []string{"link", "unlink", "whoami"} {
		t.Run(subcommand, func(t *testing.T) {
			t.Parallel()
			event := &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
				Type: discordgo.InteractionApplicationCommand, GuildID: "guild",
				Member: &discordgo.Member{User: &discordgo.User{ID: "actor"}},
				Data: discordgo.ApplicationCommandInteractionData{Name: "github", Options: []*discordgo.ApplicationCommandInteractionDataOption{
					{Name: subcommand, Type: discordgo.ApplicationCommandOptionSubCommand},
				}},
			}}
			probe := &githubCommandProbe{}
			assert.True(t, hasInteractionRoute(event))
			routeInteractionCommand(&context.InteractionContext{Interaction: event, GitHubController: probe, Dispatcher: &autocompleteResponder{}})
			assert.Equal(t, []string{subcommand}, probe.calls)
		})
	}
}
