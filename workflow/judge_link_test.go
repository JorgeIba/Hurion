package workflow

import (
	"testing"

	"github.com/JorgeIba/Hurion/app/bot/discordcommands"
	"github.com/JorgeIba/Hurion/app/controllers/interactiontransport"
	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	memberA  = "1001"
	memberB  = "1002"
	mentorID = "9001"

	messageNoPendingVerification = "You have no pending verification. Run `/judge link` to start one."
	messageNoCompilationError    = "No compilation error was found on the verification problem since the verification started. Submit one and try again."
	messageLinkedTourist         = "Linked Codeforces handle **Tourist**."
	messageHandleClaimed         = "This Codeforces handle is already linked to another member."
	messageUnknownHandle         = "Codeforces has no user with that handle."
	messageUnlinked              = "Unlinked your Codeforces account."
	messageNotLinked             = "No Codeforces account is linked."
	messageWhoisATourist         = "Linked judge accounts for <@" + memberA + ">:\n- Codeforces: **Tourist**"
	messageWhoisANone            = "No linked judge accounts for <@" + memberA + ">."
)

var verifyButtonID = interactiontransport.JudgeLinkVerifyID(service_model.JudgeCodeforces)

func judgeCommandEvent(userID, subcommand string, options ...*discordgo.ApplicationCommandInteractionDataOption) *discordgo.InteractionCreate {
	return &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		GuildID: testGuildID, ChannelID: testChannelID, Type: discordgo.InteractionApplicationCommand,
		Member: &discordgo.Member{User: &discordgo.User{ID: userID}},
		Data: discordgo.ApplicationCommandInteractionData{
			Name: discordcommands.JudgeCommandName,
			Options: []*discordgo.ApplicationCommandInteractionDataOption{
				{Name: subcommand, Type: discordgo.ApplicationCommandOptionSubCommand, Options: options},
			},
		},
	}}
}

func stringOption(name, value string) *discordgo.ApplicationCommandInteractionDataOption {
	return &discordgo.ApplicationCommandInteractionDataOption{Name: name, Type: discordgo.ApplicationCommandOptionString, Value: value}
}

func linkEvent(userID, handle string) *discordgo.InteractionCreate {
	return judgeCommandEvent(userID, discordcommands.JudgeLinkCommandName,
		stringOption(discordcommands.JudgeOptionName, string(service_model.JudgeCodeforces)),
		stringOption(discordcommands.JudgeHandleOptionName, handle))
}

func unlinkEvent(userID string) *discordgo.InteractionCreate {
	return judgeCommandEvent(userID, discordcommands.JudgeUnlinkCommandName,
		stringOption(discordcommands.JudgeOptionName, string(service_model.JudgeCodeforces)))
}

func whoisEvent(userID, targetUserID string) *discordgo.InteractionCreate {
	if targetUserID == "" {
		return judgeCommandEvent(userID, discordcommands.JudgeWhoisCommandName)
	}
	return judgeCommandEvent(userID, discordcommands.JudgeWhoisCommandName, &discordgo.ApplicationCommandInteractionDataOption{
		Name: discordcommands.JudgeUserOptionName, Type: discordgo.ApplicationCommandOptionUser, Value: targetUserID,
	})
}

func verifyEvent(userID string) *discordgo.InteractionCreate {
	return &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		GuildID: testGuildID, ChannelID: testChannelID, Type: discordgo.InteractionMessageComponent,
		Member: &discordgo.Member{User: &discordgo.User{ID: userID}},
		Data:   discordgo.MessageComponentInteractionData{CustomID: verifyButtonID, ComponentType: discordgo.ButtonComponent},
	}}
}

func newJudgeEnv(t *testing.T) *workflowEnv {
	t.Helper()
	env := setupWorkflowEnv(t)
	env.Judge.addHandle("Tourist")
	return env
}

func (env *workflowEnv) lastEditContent(t *testing.T) string {
	t.Helper()
	require.NotEmpty(t, env.Responder.edits, "expected an edited response")
	return *env.Responder.edits[len(env.Responder.edits)-1].response.Content
}

func (env *workflowEnv) lastEditComponents(t *testing.T) []discordgo.MessageComponent {
	t.Helper()
	require.NotEmpty(t, env.Responder.edits, "expected an edited response")
	components := env.Responder.edits[len(env.Responder.edits)-1].response.Components
	require.NotNil(t, components, "edit must set components explicitly")
	return *components
}

func (env *workflowEnv) lastFollowupContent(t *testing.T) string {
	t.Helper()
	require.NotEmpty(t, env.Responder.followups, "expected a follow-up message")
	followup := env.Responder.followups[len(env.Responder.followups)-1]
	assert.Equal(t, discordgo.MessageFlagsEphemeral, followup.Flags, "follow-up must be private")
	return followup.Content
}

func (env *workflowEnv) lastResponse(t *testing.T) *discordgo.InteractionResponse {
	t.Helper()
	require.NotEmpty(t, env.Responder.responses, "expected an interaction response")
	return env.Responder.responses[len(env.Responder.responses)-1].response
}

func (env *workflowEnv) assertPrivateDeferral(t *testing.T) {
	t.Helper()
	response := env.lastResponse(t)
	assert.Equal(t, discordgo.InteractionResponseDeferredChannelMessageWithSource, response.Type)
	assert.Equal(t, discordgo.MessageFlagsEphemeral, response.Data.Flags)
}

func (env *workflowEnv) assertPrivateReply(t *testing.T, want string) {
	t.Helper()
	response := env.lastResponse(t)
	assert.Equal(t, discordgo.InteractionResponseChannelMessageWithSource, response.Type)
	assert.Equal(t, discordgo.MessageFlagsEphemeral, response.Data.Flags)
	assert.Equal(t, want, response.Data.Content)
}

func (env *workflowEnv) assertHasVerifyButton(t *testing.T) {
	t.Helper()
	components := env.lastEditComponents(t)
	require.Len(t, components, 1)
	row, ok := components[0].(discordgo.ActionsRow)
	require.True(t, ok, "expected an action row")
	require.Len(t, row.Components, 1)
	button, ok := row.Components[0].(discordgo.Button)
	require.True(t, ok, "expected a button")
	assert.Equal(t, verifyButtonID, button.CustomID)
}

func (env *workflowEnv) assertNoComponents(t *testing.T) {
	t.Helper()
	assert.Empty(t, env.lastEditComponents(t), "edit must not offer a Verify button")
}

func (env *workflowEnv) linkedHandles(t *testing.T, userID string) []string {
	t.Helper()
	accounts, err := env.DB.GetJudgeAccountsByUserID(userID)
	require.NoError(t, err)
	handles := []string{}
	for _, account := range accounts {
		handles = append(handles, account.Handle)
	}
	return handles
}

func (env *workflowEnv) startLink(t *testing.T, userID, handle string) {
	t.Helper()
	env.handleInteractionEvent(linkEvent(userID, handle))
	env.assertPrivateDeferral(t)
	env.assertHasVerifyButton(t)
}

func (env *workflowEnv) completeLink(t *testing.T, userID, handle string) {
	t.Helper()
	env.Judge.addVerificationCompilationError(handle)
	env.handleInteractionEvent(verifyEvent(userID))
}

func TestWorkflow_JudgeLink_VerifiesOwnershipAndStoresAccount(t *testing.T) {
	t.Parallel()
	env := newJudgeEnv(t)

	env.handleInteractionEvent(linkEvent(memberA, "tourist"))
	env.assertPrivateDeferral(t)
	assert.Contains(t, env.lastEditContent(t), "Linking Codeforces handle **Tourist**")
	assert.Contains(t, env.lastEditContent(t), env.Judge.verificationProblem.URL)
	env.assertHasVerifyButton(t)
	assert.Empty(t, env.linkedHandles(t, memberA), "no account before verification")

	env.handleInteractionEvent(verifyEvent(memberA))
	assert.Contains(t, env.lastFollowupContent(t), messageNoCompilationError)
	assert.Empty(t, env.linkedHandles(t, memberA), "no account after a failed verification")

	env.completeLink(t, memberA, "tourist")
	assert.Equal(t, []string{"Tourist"}, env.linkedHandles(t, memberA))
	assert.Equal(t, messageLinkedTourist, env.lastEditContent(t))
	env.assertNoComponents(t)
}

func TestWorkflow_JudgeLink_OtherMemberCannotCompleteChallenge(t *testing.T) {
	t.Parallel()
	env := newJudgeEnv(t)
	env.startLink(t, memberA, "tourist")
	env.Judge.addVerificationCompilationError("tourist")

	env.handleInteractionEvent(verifyEvent(memberB))
	assert.Equal(t, messageNoPendingVerification, env.lastFollowupContent(t))
	assert.Empty(t, env.linkedHandles(t, memberA))
	assert.Empty(t, env.linkedHandles(t, memberB))

	env.handleInteractionEvent(verifyEvent(memberA))
	assert.Equal(t, []string{"Tourist"}, env.linkedHandles(t, memberA))
	assert.Equal(t, messageLinkedTourist, env.lastEditContent(t))
}

func TestWorkflow_JudgeLink_HandleClaimedByAnotherMember(t *testing.T) {
	t.Parallel()
	env := newJudgeEnv(t)
	env.startLink(t, memberA, "tourist")
	env.completeLink(t, memberA, "tourist")
	require.Equal(t, []string{"Tourist"}, env.linkedHandles(t, memberA))

	env.handleInteractionEvent(linkEvent(memberB, "TOURIST"))
	env.assertPrivateDeferral(t)
	assert.Equal(t, messageHandleClaimed, env.lastEditContent(t))
	env.assertNoComponents(t)

	env.handleInteractionEvent(verifyEvent(memberB))
	assert.Equal(t, messageNoPendingVerification, env.lastFollowupContent(t))
	assert.Empty(t, env.linkedHandles(t, memberB))
}

func TestWorkflow_JudgeLink_UnknownHandle(t *testing.T) {
	t.Parallel()
	env := newJudgeEnv(t)

	env.handleInteractionEvent(linkEvent(memberA, "nobody"))
	env.assertPrivateDeferral(t)
	assert.Equal(t, messageUnknownHandle, env.lastEditContent(t))
	env.assertNoComponents(t)

	env.handleInteractionEvent(verifyEvent(memberA))
	assert.Equal(t, messageNoPendingVerification, env.lastFollowupContent(t))
	assert.Empty(t, env.linkedHandles(t, memberA))
}

func TestWorkflow_JudgeUnlinkAndWhois(t *testing.T) {
	t.Parallel()
	env := newJudgeEnv(t)
	env.setRoles(mentorID, []string{"mentor_role"})
	env.startLink(t, memberA, "tourist")
	env.completeLink(t, memberA, "tourist")

	env.handleInteractionEvent(whoisEvent(memberA, ""))
	env.assertPrivateReply(t, messageWhoisATourist)

	env.handleInteractionEvent(whoisEvent(mentorID, memberA))
	env.assertPrivateReply(t, messageWhoisATourist)

	env.handleInteractionEvent(unlinkEvent(memberA))
	env.assertPrivateReply(t, messageUnlinked)
	assert.Empty(t, env.linkedHandles(t, memberA))

	env.handleInteractionEvent(whoisEvent(memberA, ""))
	env.assertPrivateReply(t, messageWhoisANone)

	env.handleInteractionEvent(unlinkEvent(memberA))
	env.assertPrivateReply(t, messageNotLinked)
}

func TestWorkflow_JudgeLink_RelinkReplacesHandle(t *testing.T) {
	t.Parallel()
	env := newJudgeEnv(t)
	env.Judge.addHandle("a")
	env.Judge.addHandle("b")

	env.startLink(t, memberA, "a")
	env.completeLink(t, memberA, "a")
	require.Equal(t, []string{"a"}, env.linkedHandles(t, memberA))

	env.startLink(t, memberA, "b")
	env.completeLink(t, memberA, "b")
	assert.Equal(t, []string{"b"}, env.linkedHandles(t, memberA))
}
