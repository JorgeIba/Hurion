package discord

import (
	"fmt"
	"strings"

	"github.com/JorgeIba/Hurion/app/providers/github"
	"github.com/bwmarrin/discordgo"
)

const (
	pullRequestOpenColor   = 0x238636
	pullRequestMergedColor = 0x8957E5
	maxThreadNameRunes     = 100
	maxEmbedTitleRunes     = 256
)

// BuildPullRequestAnnouncement pings roleID and the linked reviewers, and shows the PR.
// Only that role and those users may be mentioned.
func BuildPullRequestAnnouncement(roleID string, pr github.PullRequest, details github.PullRequestDetails, reviewers []string, userIDs map[string]string) *discordgo.MessageSend {
	content := fmt.Sprintf("<@&%s>", roleID)
	var mentioned []string
	if len(reviewers) > 0 {
		var line string
		line, mentioned = formatReviewRequest(reviewers, userIDs)
		content += "\n" + line
	}
	return &discordgo.MessageSend{
		Content: content,
		Embeds:  []*discordgo.MessageEmbed{BuildPullRequestEmbed(pr, details, false)},
		AllowedMentions: &discordgo.MessageAllowedMentions{
			Parse: []discordgo.AllowedMentionType{},
			Roles: []string{roleID},
			Users: mentioned,
		},
	}
}

// BuildReviewRequestedMessage is posted in the PR's thread. Only the linked reviewers are pinged.
func BuildReviewRequestedMessage(reviewers []string, userIDs map[string]string) *discordgo.MessageSend {
	content, mentioned := formatReviewRequest(reviewers, userIDs)
	return &discordgo.MessageSend{
		Content:         content,
		AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}, Users: mentioned},
	}
}

// formatReviewRequest mentions reviewers linked in userIDs (keyed by lowercase login);
// unlinked logins and "org/team" stay plain text. It returns the mentioned user IDs.
func formatReviewRequest(reviewers []string, userIDs map[string]string) (string, []string) {
	names := make([]string, len(reviewers))
	var mentioned []string
	for i, reviewer := range reviewers {
		names[i] = reviewer
		if userID, ok := userIDs[strings.ToLower(reviewer)]; ok {
			names[i] = "<@" + userID + ">"
			mentioned = append(mentioned, userID)
		}
	}
	return "👀 Review requested: " + strings.Join(names, ", "), mentioned
}

// BuildPullRequestEmbed renders the announcement's root embed; merged turns it purple and marks it "Merged".
func BuildPullRequestEmbed(pr github.PullRequest, details github.PullRequestDetails, merged bool) *discordgo.MessageEmbed {
	title := fmt.Sprintf("#%d %s", pr.Number, pr.Title)
	color := pullRequestOpenColor
	if merged {
		title = "[Merged] " + title
		color = pullRequestMergedColor
	}
	fields := []*discordgo.MessageEmbedField{
		{Name: "Branch", Value: fmt.Sprintf("`%s` → `%s`", codeSafe(pr.HeadRef), codeSafe(pr.BaseRef)), Inline: true},
		{Name: "Changes", Value: fmt.Sprintf("+%d −%d", details.Additions, details.Deletions), Inline: true},
	}
	if len(pr.Labels) > 0 {
		fields = append(fields, &discordgo.MessageEmbedField{Name: "Labels", Value: strings.Join(pr.Labels, ", ")})
	}
	return &discordgo.MessageEmbed{
		Title:  truncateRunes(title, maxEmbedTitleRunes),
		URL:    pr.HTMLURL,
		Color:  color,
		Author: &discordgo.MessageEmbedAuthor{Name: pr.AuthorLogin, IconURL: pr.AuthorAvatarURL},
		Fields: fields,
	}
}

// PullRequestThreadName is "PR #N · <title>", cut to Discord's 100-character thread name limit.
func PullRequestThreadName(pr github.PullRequest) string {
	return truncateRunes(fmt.Sprintf("PR #%d · %s", pr.Number, pr.Title), maxThreadNameRunes)
}

// BuildPullRequestMergedMessage is posted in the PR's thread. The login is plain text, so nobody is pinged.
func BuildPullRequestMergedMessage(mergedBy, baseRef string) *discordgo.MessageSend {
	content := fmt.Sprintf("✅ Merged into `%s`", codeSafe(baseRef))
	if mergedBy != "" {
		content = fmt.Sprintf("✅ Merged by @%s into `%s`", mergedBy, codeSafe(baseRef))
	}
	return &discordgo.MessageSend{
		Content:         content,
		AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}},
	}
}

// codeSafe keeps a git ref (which may contain backticks) from closing its inline code span.
func codeSafe(ref string) string {
	return strings.ReplaceAll(ref, "`", "'")
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
