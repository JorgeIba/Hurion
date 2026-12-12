package discord

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/JorgeIba/Hurion/app/providers/github"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testPR = github.PullRequest{
	Number:          138,
	Title:           "Fix gateway",
	HTMLURL:         "https://github.com/o/r/pull/138",
	AuthorLogin:     "alice",
	AuthorAvatarURL: "https://avatars/alice",
	HeadRef:         "fix",
	BaseRef:         "main",
	Labels:          []string{"bug", "infra"},
}

func TestBuildPullRequestAnnouncement(t *testing.T) {
	t.Parallel()
	msg := BuildPullRequestAnnouncement("role1", testPR, github.PullRequestDetails{Additions: 12, Deletions: 3}, nil, nil)

	assert.Equal(t, "<@&role1>", msg.Content)
	assert.Equal(t, &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}, Roles: []string{"role1"}}, msg.AllowedMentions)
	require.Len(t, msg.Embeds, 1)
	embed := msg.Embeds[0]
	assert.Equal(t, "#138 Fix gateway", embed.Title)
	assert.Equal(t, testPR.HTMLURL, embed.URL)
	assert.Equal(t, pullRequestOpenColor, embed.Color)
	assert.Equal(t, &discordgo.MessageEmbedAuthor{Name: "alice", IconURL: "https://avatars/alice"}, embed.Author)
	require.Len(t, embed.Fields, 3)
	assert.Equal(t, "`fix` → `main`", embed.Fields[0].Value)
	assert.Equal(t, "+12 −3", embed.Fields[1].Value)
	assert.Equal(t, "bug, infra", embed.Fields[2].Value)
}

func TestBuildPullRequestEmbed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		pr         github.PullRequest
		merged     bool
		wantTitle  string
		wantColor  int
		wantFields int
	}{
		{name: "merged is purple and marked", pr: testPR, merged: true, wantTitle: "[Merged] #138 Fix gateway", wantColor: pullRequestMergedColor, wantFields: 3},
		{name: "no labels field without labels", pr: github.PullRequest{Number: 1, Title: "x"}, wantTitle: "#1 x", wantColor: pullRequestOpenColor, wantFields: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			embed := BuildPullRequestEmbed(tt.pr, github.PullRequestDetails{}, tt.merged)
			assert.Equal(t, tt.wantTitle, embed.Title)
			assert.Equal(t, tt.wantColor, embed.Color)
			assert.Len(t, embed.Fields, tt.wantFields)
		})
	}
}

func TestPullRequestThreadName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		title string
		want  string
	}{
		{name: "short title is kept", title: "Fix gateway", want: "PR #138 · Fix gateway"},
		{name: "long multibyte title is cut to 100 runes", title: strings.Repeat("ñ", 150), want: "PR #138 · " + strings.Repeat("ñ", 89) + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pr := testPR
			pr.Title = tt.title
			got := PullRequestThreadName(pr)
			assert.Equal(t, tt.want, got)
			assert.LessOrEqual(t, utf8.RuneCountInString(got), 100)
		})
	}
}

func TestBuildPullRequestMergedMessage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		mergedBy string
		baseRef  string
		want     string
	}{
		{name: "names the merger", mergedBy: "bob", baseRef: "main", want: "✅ Merged by @bob into `main`"},
		{name: "omits an unknown merger", baseRef: "main", want: "✅ Merged into `main`"},
		{name: "backticks in the ref cannot close the code span", mergedBy: "bob", baseRef: "a`b", want: "✅ Merged by @bob into `a'b`"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			msg := BuildPullRequestMergedMessage(tt.mergedBy, tt.baseRef)
			assert.Equal(t, tt.want, msg.Content)
			assert.Equal(t, &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}}, msg.AllowedMentions)
		})
	}
}

func TestBuildPullRequestEmbedEscapesBackticksInRefs(t *testing.T) {
	t.Parallel()
	pr := testPR
	pr.HeadRef, pr.BaseRef = "fix`x", "ma`in"
	embed := BuildPullRequestEmbed(pr, github.PullRequestDetails{}, false)
	assert.Equal(t, "`fix'x` → `ma'in`", embed.Fields[0].Value)
}

func TestReviewRequestMentions(t *testing.T) {
	t.Parallel()
	userIDs := map[string]string{"bob": "111", "dave": "222"}
	reviewers := []string{"Bob", "carol", "o/mentors"}
	wantLine := "👀 Review requested: <@111>, carol, o/mentors"

	announcement := BuildPullRequestAnnouncement("role1", testPR, github.PullRequestDetails{}, reviewers, userIDs)
	assert.Equal(t, "<@&role1>\n"+wantLine, announcement.Content)
	assert.Equal(t, &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}, Roles: []string{"role1"}, Users: []string{"111"}}, announcement.AllowedMentions)

	thread := BuildReviewRequestedMessage(reviewers, userIDs)
	assert.Equal(t, wantLine, thread.Content)
	assert.Equal(t, &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}, Users: []string{"111"}}, thread.AllowedMentions)

	unlinked := BuildReviewRequestedMessage([]string{"carol"}, nil)
	assert.Equal(t, "👀 Review requested: carol", unlinked.Content)
	assert.Empty(t, unlinked.AllowedMentions.Users, "nobody is pinged")
}
