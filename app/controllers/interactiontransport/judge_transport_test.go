package interactiontransport

import (
	"strings"
	"testing"

	"github.com/JorgeIba/Hurion/app/bot/discordcommands"
	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJudgeLinkVerifyIDRoundTrip(t *testing.T) {
	t.Parallel()
	customID := JudgeLinkVerifyID(service_model.JudgeCodeforces)
	assert.Equal(t, "huron:judge:link:verify|codeforces", customID)
	assert.Equal(t, discordcommands.VerifyJudgeLink, ComponentAction(customID), "the router must recognize the verify button")

	judge, err := ParseJudgeLinkVerifyID(customID)
	require.NoError(t, err)
	assert.Equal(t, service_model.JudgeCodeforces, judge)
}

func TestParseJudgeLinkVerifyIDRejectsInvalidIDs(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		customID string
	}{
		{name: "missing judge", customID: "huron:judge:link:verify"},
		{name: "empty judge", customID: "huron:judge:link:verify|"},
		{name: "unknown judge", customID: "huron:judge:link:verify|atcoder"},
		{name: "non-canonical judge casing", customID: "huron:judge:link:verify|Codeforces"},
		{name: "extra segment", customID: "huron:judge:link:verify|codeforces|x"},
		{name: "other action", customID: "huron:ac:proposal:approve|codeforces"},
		{name: "overlong unknown judge", customID: "huron:judge:link:verify|" + strings.Repeat("a", maxCustomIDLength)},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseJudgeLinkVerifyID(test.customID)
			assert.Error(t, err)
		})
	}
}

func judgeCommandData(subcommand string, options ...*discordgo.ApplicationCommandInteractionDataOption) discordgo.ApplicationCommandInteractionData {
	return discordgo.ApplicationCommandInteractionData{
		Name: discordcommands.JudgeCommandName,
		Options: []*discordgo.ApplicationCommandInteractionDataOption{{
			Name: subcommand, Type: discordgo.ApplicationCommandOptionSubCommand, Options: options,
		}},
	}
}

func stringDataOption(name, value string) *discordgo.ApplicationCommandInteractionDataOption {
	return &discordgo.ApplicationCommandInteractionDataOption{Name: name, Type: discordgo.ApplicationCommandOptionString, Value: value}
}

func TestParseJudgeLinkOptions(t *testing.T) {
	t.Parallel()
	judge, handle, err := ParseJudgeLinkOptions(judgeCommandData("link", stringDataOption("judge", "codeforces"), stringDataOption("handle", " tourist ")))
	require.NoError(t, err)
	assert.Equal(t, service_model.JudgeCodeforces, judge)
	assert.Equal(t, "tourist", handle)

	for name, data := range map[string]discordgo.ApplicationCommandInteractionData{
		"missing handle":   judgeCommandData("link", stringDataOption("judge", "codeforces")),
		"blank handle":     judgeCommandData("link", stringDataOption("judge", "codeforces"), stringDataOption("handle", "  ")),
		"unknown judge":    judgeCommandData("link", stringDataOption("judge", "atcoder"), stringDataOption("handle", "x")),
		"wrong subcommand": judgeCommandData("unlink", stringDataOption("judge", "codeforces"), stringDataOption("handle", "x")),
	} {
		_, _, err := ParseJudgeLinkOptions(data)
		assert.Error(t, err, name)
	}
}

func TestParseJudgeUnlinkAndWhoisOptions(t *testing.T) {
	t.Parallel()
	judge, err := ParseJudgeUnlinkOptions(judgeCommandData("unlink", stringDataOption("judge", "codeforces")))
	require.NoError(t, err)
	assert.Equal(t, service_model.JudgeCodeforces, judge)
	_, err = ParseJudgeUnlinkOptions(judgeCommandData("unlink"))
	assert.Error(t, err)

	userID, err := ParseJudgeWhoisOptions(judgeCommandData("whois"))
	require.NoError(t, err)
	assert.Empty(t, userID, "no user option means the invoker")

	userOption := &discordgo.ApplicationCommandInteractionDataOption{Name: "user", Type: discordgo.ApplicationCommandOptionUser, Value: "123"}
	userID, err = ParseJudgeWhoisOptions(judgeCommandData("whois", userOption))
	require.NoError(t, err)
	assert.Equal(t, "123", userID)

	_, err = ParseJudgeWhoisOptions(judgeCommandData("whois", stringDataOption("user", "123")))
	assert.Error(t, err, "a string option is not a user")
}
