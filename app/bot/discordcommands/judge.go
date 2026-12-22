package discordcommands

import (
	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/bwmarrin/discordgo"
)

const (
	JudgeCommandName       = "judge"
	JudgeLinkCommandName   = "link"
	JudgeUnlinkCommandName = "unlink"
	JudgeWhoisCommandName  = "whois"
	JudgeOptionName        = "judge"
	JudgeHandleOptionName  = "handle"
	JudgeUserOptionName    = "user"

	JudgeHandleMaxLength = 24
)

const VerifyJudgeLink Action = "huron:judge:link:verify"

func JudgeSlashCommand() *discordgo.ApplicationCommand {
	return &discordgo.ApplicationCommand{
		Type:        discordgo.ChatApplicationCommand,
		Name:        JudgeCommandName,
		Description: "Link and look up online judge accounts",
		Options: []*discordgo.ApplicationCommandOption{
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        JudgeLinkCommandName,
				Description: "Link your online judge handle",
				Options: []*discordgo.ApplicationCommandOption{
					judgeChoiceOption(),
					{
						Type:        discordgo.ApplicationCommandOptionString,
						Name:        JudgeHandleOptionName,
						Description: "Your handle on the judge",
						Required:    true,
						MaxLength:   JudgeHandleMaxLength,
					},
				},
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        JudgeUnlinkCommandName,
				Description: "Unlink your online judge handle",
				Options:     []*discordgo.ApplicationCommandOption{judgeChoiceOption()},
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        JudgeWhoisCommandName,
				Description: "Show the judge handles linked to a member",
				Options: []*discordgo.ApplicationCommandOption{{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        JudgeUserOptionName,
					Description: "Member to look up; defaults to yourself",
				}},
			},
		},
	}
}

func judgeChoiceOption() *discordgo.ApplicationCommandOption {
	choices := make([]*discordgo.ApplicationCommandOptionChoice, len(service_model.KnownJudgeCodes))
	for i, code := range service_model.KnownJudgeCodes {
		choices[i] = &discordgo.ApplicationCommandOptionChoice{Name: code.DisplayName(), Value: string(code)}
	}
	return &discordgo.ApplicationCommandOption{
		Type:        discordgo.ApplicationCommandOptionString,
		Name:        JudgeOptionName,
		Description: "Online judge",
		Required:    true,
		Choices:     choices,
	}
}
