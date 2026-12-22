package discord

import (
	"fmt"
	"strings"
	"time"

	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/bwmarrin/discordgo"
)

const verifyButtonLabel = "Verify"

var markdownEscaper = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "~", `\~`, "|", `\|`,
	">", `\>`, "#", `\#`, "[", `\[`, "]", `\]`, "(", `\(`, ")", `\)`, "<", `\<`, "@", `\@`, ":", `\:`,
)

type JudgeHandle struct {
	JudgeName string
	Handle    string
}

func EscapeMarkdown(text string) string {
	return markdownEscaper.Replace(text)
}

func BuildJudgeLinkInstructions(judgeName, handle string, problem service_model.VerificationProblem, ttl time.Duration, verifyID string) *discordgo.WebhookEdit {
	content := fmt.Sprintf(
		"Linking %s handle **%s**.\n1. Submit any code that fails to compile to [%s](%s).\n2. Press **%s** within %d minutes.",
		judgeName, EscapeMarkdown(handle), EscapeMarkdown(problem.Name), problem.URL, verifyButtonLabel, int(ttl.Minutes()))
	components := []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		discordgo.Button{Label: verifyButtonLabel, Style: discordgo.PrimaryButton, CustomID: verifyID},
	}}}
	return &discordgo.WebhookEdit{
		Content:         &content,
		Components:      &components,
		AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}},
	}
}

func BuildJudgeLinked(judgeName, handle string) *discordgo.WebhookEdit {
	content := fmt.Sprintf("Linked %s handle **%s**.", judgeName, EscapeMarkdown(handle))
	components := []discordgo.MessageComponent{}
	return &discordgo.WebhookEdit{
		Content:         &content,
		Components:      &components,
		AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}},
	}
}

func FormatJudgeWhois(targetUserID string, handles []JudgeHandle) string {
	if len(handles) == 0 {
		return fmt.Sprintf("No linked judge accounts for <@%s>.", targetUserID)
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "Linked judge accounts for <@%s>:", targetUserID)
	for _, handle := range handles {
		fmt.Fprintf(&builder, "\n- %s: **%s**", handle.JudgeName, EscapeMarkdown(handle.Handle))
	}
	return builder.String()
}
