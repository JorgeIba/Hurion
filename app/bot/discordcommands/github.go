package discordcommands

import "github.com/bwmarrin/discordgo"

const (
	GitHubCommandName       = "github"
	GitHubLinkCommandName   = "link"
	GitHubUnlinkCommandName = "unlink"
	GitHubWhoamiCommandName = "whoami"
	GitHubLoginOptionName   = "login"
	GitHubUserOptionName    = "user"
)

func GitHubSlashCommand() *discordgo.ApplicationCommand {
	userOption := &discordgo.ApplicationCommandOption{
		Type:        discordgo.ApplicationCommandOptionUser,
		Name:        GitHubUserOptionName,
		Description: "Admins only: the Discord user; defaults to yourself",
	}
	return &discordgo.ApplicationCommand{
		Type:        discordgo.ChatApplicationCommand,
		Name:        GitHubCommandName,
		Description: "Link your GitHub login so PR review requests ping you",
		Options: []*discordgo.ApplicationCommandOption{
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        GitHubLinkCommandName,
				Description: "Link a GitHub login to your Discord account",
				Options: []*discordgo.ApplicationCommandOption{
					{
						Type:        discordgo.ApplicationCommandOptionString,
						Name:        GitHubLoginOptionName,
						Description: "Your GitHub login",
						Required:    true,
						MaxLength:   39,
					},
					userOption,
				},
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        GitHubUnlinkCommandName,
				Description: "Remove your GitHub link",
				Options:     []*discordgo.ApplicationCommandOption{userOption},
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        GitHubWhoamiCommandName,
				Description: "Show your linked GitHub login",
			},
		},
	}
}
