package discordcommands

import (
	"testing"

	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func subcommand(t *testing.T, name string) *discordgo.ApplicationCommandOption {
	t.Helper()
	for _, option := range JudgeSlashCommand().Options {
		if option.Name == name {
			return option
		}
	}
	require.Failf(t, "missing subcommand", "subcommand %q is not defined", name)
	return nil
}

func TestJudgeSlashCommandDefinesExactlyTheJudgeSubcommands(t *testing.T) {
	t.Parallel()
	command := JudgeSlashCommand()
	names := make([]string, len(command.Options))
	for i, option := range command.Options {
		names[i] = option.Name
		assert.Equal(t, discordgo.ApplicationCommandOptionSubCommand, option.Type)
	}
	assert.Equal(t, "judge", command.Name)
	assert.Equal(t, []string{"link", "unlink", "whois"}, names)
}

func TestJudgeChoicesMatchKnownJudgeCodes(t *testing.T) {
	t.Parallel()
	for _, name := range []string{JudgeLinkCommandName, JudgeUnlinkCommandName} {
		judge := subcommand(t, name).Options[0]
		assert.Equal(t, JudgeOptionName, judge.Name)
		assert.True(t, judge.Required)

		var values []service_model.JudgeCode
		for _, choice := range judge.Choices {
			values = append(values, service_model.JudgeCode(choice.Value.(string)))
			assert.NotEmpty(t, choice.Name, "every judge needs a display name")
		}
		assert.Equal(t, service_model.KnownJudgeCodes, values, name)
	}
	assert.Equal(t, "Codeforces", subcommand(t, JudgeLinkCommandName).Options[0].Choices[0].Name)
}

func TestJudgeLinkHandleOptionIsRequiredAndBounded(t *testing.T) {
	t.Parallel()
	handle := subcommand(t, JudgeLinkCommandName).Options[1]
	assert.Equal(t, JudgeHandleOptionName, handle.Name)
	assert.Equal(t, discordgo.ApplicationCommandOptionString, handle.Type)
	assert.True(t, handle.Required)
	assert.Equal(t, 24, handle.MaxLength)
}

func TestJudgeWhoisUserOptionIsOptionalUser(t *testing.T) {
	t.Parallel()
	options := subcommand(t, JudgeWhoisCommandName).Options
	require.Len(t, options, 1)
	assert.Equal(t, JudgeUserOptionName, options[0].Name)
	assert.Equal(t, discordgo.ApplicationCommandOptionUser, options[0].Type)
	assert.False(t, options[0].Required)
}
