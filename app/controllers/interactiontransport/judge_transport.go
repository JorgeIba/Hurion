package interactiontransport

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/JorgeIba/Hurion/app/bot/discordcommands"
	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/bwmarrin/discordgo"
)

var (
	errJudgeLinkUsage   = errors.New("Use `/judge link` with a judge and your handle.")
	errJudgeUnlinkUsage = errors.New("Use `/judge unlink` with a judge.")
	errJudgeWhoisUsage  = errors.New("Use `/judge whois` with an optional member.")
)

func JudgeLinkVerifyID(judge service_model.JudgeCode) string {
	return string(discordcommands.VerifyJudgeLink) + batchActionSeparator + string(judge)
}

func ParseJudgeLinkVerifyID(customID string) (service_model.JudgeCode, error) {
	rawJudge, err := parseBatchActionID(customID, discordcommands.VerifyJudgeLink, "invalid judge verification button")
	if err != nil {
		return "", err
	}
	judge, err := service_model.ParseJudgeCode(rawJudge)
	if err != nil || string(judge) != rawJudge {
		return "", fmt.Errorf("invalid judge verification button")
	}
	return judge, nil
}

func ParseJudgeLinkOptions(data discordgo.ApplicationCommandInteractionData) (service_model.JudgeCode, string, error) {
	options, err := judgeSubcommandOptions(data, discordcommands.JudgeLinkCommandName, errJudgeLinkUsage)
	if err != nil {
		return "", "", err
	}

	judge, err := judgeOption(options, errJudgeLinkUsage)
	if err != nil {
		return "", "", err
	}

	handle, ok := stringOption(options[discordcommands.JudgeHandleOptionName])
	handle = strings.TrimSpace(handle)
	if !ok || handle == "" || len(options) != 2 {
		return "", "", errJudgeLinkUsage
	}
	return judge, handle, nil
}

func ParseJudgeUnlinkOptions(data discordgo.ApplicationCommandInteractionData) (service_model.JudgeCode, error) {
	options, err := judgeSubcommandOptions(data, discordcommands.JudgeUnlinkCommandName, errJudgeUnlinkUsage)
	if err != nil {
		return "", err
	}
	if len(options) != 1 {
		return "", errJudgeUnlinkUsage
	}
	return judgeOption(options, errJudgeUnlinkUsage)
}

func ParseJudgeWhoisOptions(data discordgo.ApplicationCommandInteractionData) (string, error) {
	options, err := judgeSubcommandOptions(data, discordcommands.JudgeWhoisCommandName, errJudgeWhoisUsage)
	if err != nil {
		return "", err
	}
	if len(options) == 0 {
		return "", nil
	}

	user := options[discordcommands.JudgeUserOptionName]
	userID, ok := stringOption(user)
	id, parseErr := strconv.ParseUint(userID, 10, 64)
	if len(options) != 1 || !ok || user.Type != discordgo.ApplicationCommandOptionUser || parseErr != nil || id == 0 {
		return "", errJudgeWhoisUsage
	}
	return userID, nil
}

func judgeSubcommandOptions(data discordgo.ApplicationCommandInteractionData, subcommand string, usage error) (map[string]*discordgo.ApplicationCommandInteractionDataOption, error) {
	if data.Name != discordcommands.JudgeCommandName ||
		len(data.Options) != 1 ||
		data.Options[0] == nil ||
		data.Options[0].Type != discordgo.ApplicationCommandOptionSubCommand ||
		data.Options[0].Name != subcommand {
		return nil, usage
	}

	options := map[string]*discordgo.ApplicationCommandInteractionDataOption{}
	for _, option := range data.Options[0].Options {
		if option == nil || options[option.Name] != nil {
			return nil, usage
		}
		options[option.Name] = option
	}
	return options, nil
}

func judgeOption(options map[string]*discordgo.ApplicationCommandInteractionDataOption, usage error) (service_model.JudgeCode, error) {
	option := options[discordcommands.JudgeOptionName]
	raw, ok := stringOption(option)
	if !ok || option.Type != discordgo.ApplicationCommandOptionString {
		return "", usage
	}
	judge, err := service_model.ParseJudgeCode(raw)
	if err != nil {
		return "", usage
	}
	return judge, nil
}

func stringOption(option *discordgo.ApplicationCommandInteractionDataOption) (string, bool) {
	if option == nil {
		return "", false
	}
	value, ok := option.Value.(string)
	return value, ok
}
