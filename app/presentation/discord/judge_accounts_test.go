package discord

import (
	"testing"
	"time"

	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEscapeMarkdownNeutralizesFormattingAndMentions(t *testing.T) {
	t.Parallel()
	assert.Equal(t, `a\_b\*c\@everyone`, EscapeMarkdown("a_b*c@everyone"))
	assert.Equal(t, "plain.handle-1", EscapeMarkdown("plain.handle-1"))
}

func TestBuildJudgeLinkInstructionsShowsProblemAndVerifyButton(t *testing.T) {
	t.Parallel()
	problem := service_model.VerificationProblem{Name: "Watermelon", URL: "https://codeforces.com/problemset/problem/4/A"}

	edit := BuildJudgeLinkInstructions("Codeforces", "Tou_rist", problem, 10*time.Minute, "verify-id")

	require.NotNil(t, edit.Content)
	assert.Contains(t, *edit.Content, `**Tou\_rist**`)
	assert.Contains(t, *edit.Content, "[Watermelon](https://codeforces.com/problemset/problem/4/A)")
	assert.Contains(t, *edit.Content, "within 10 minutes")
	require.NotNil(t, edit.Components)
	row, ok := (*edit.Components)[0].(discordgo.ActionsRow)
	require.True(t, ok)
	button, ok := row.Components[0].(discordgo.Button)
	require.True(t, ok)
	assert.Equal(t, "verify-id", button.CustomID)
	assert.Empty(t, edit.AllowedMentions.Parse)
}

func TestBuildJudgeLinkedRemovesComponents(t *testing.T) {
	t.Parallel()
	edit := BuildJudgeLinked("Codeforces", "tourist")
	assert.Equal(t, "Linked Codeforces handle **tourist**.", *edit.Content)
	require.NotNil(t, edit.Components)
	assert.Empty(t, *edit.Components)
}

func TestFormatJudgeWhois(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "No linked judge accounts for <@1>.", FormatJudgeWhois("1", nil))
	assert.Equal(t, "Linked judge accounts for <@1>:\n- Codeforces: **tourist**",
		FormatJudgeWhois("1", []JudgeHandle{{JudgeName: "Codeforces", Handle: "tourist"}}))
}
