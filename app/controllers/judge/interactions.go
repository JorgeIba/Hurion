package judge

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	controllers_common "github.com/JorgeIba/Hurion/app/controllers/common"
	"github.com/JorgeIba/Hurion/app/controllers/interactiontransport"
	"github.com/JorgeIba/Hurion/app/customerr/serviceerr"
	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/JorgeIba/Hurion/app/presentation/discord"
	"github.com/JorgeIba/Hurion/app/services"
	"github.com/JorgeIba/Hurion/app/services/service_model"
	"github.com/bwmarrin/discordgo"
)

const (
	messageMemberRequired   = "Judge commands require an identified server member."
	messageNoPendingLink    = "You have no pending verification. Run `/judge link` to start one."
	messageLinkExpired      = "The verification expired. Run `/judge link` again to start over."
	messageInvalidVerifyBtn = "This verification button is not valid."
	messageInternal         = "Something went wrong, try again later."
	messageUnlinkedFormat   = "Unlinked your %s account."
)

type InteractionController struct {
	services   *services.Services
	responder  dispatcher.InteractionResponder
	challenges *linkChallengeCache
}

func NewInteractionController(svcs *services.Services, responder dispatcher.InteractionResponder) *InteractionController {
	return &InteractionController{services: svcs, responder: responder, challenges: newLinkChallengeCache(nil)}
}

func (ctrl *InteractionController) HandleLinkInteraction(event *discordgo.InteractionCreate) {
	if event == nil || event.Interaction == nil {
		return
	}
	if !hasIdentifiedMember(event) {
		ctrl.responder.RespondPrivately(event.Interaction, messageMemberRequired)
		return
	}

	judgeCode, handle, err := interactiontransport.ParseJudgeLinkOptions(event.ApplicationCommandData())
	if err != nil {
		ctrl.responder.RespondPrivately(event.Interaction, err.Error())
		return
	}

	if err := ctrl.deferPrivately(event.Interaction); err != nil {
		return
	}

	user := controllers_common.MapMemberToUser(event.Member)
	challenge, err := ctrl.services.JudgeAccount.StartLink(context.Background(), user, judgeCode, handle)
	if err != nil {
		logger.Log.Warnf("Could not start judge link: user=%s judge=%s error=%v", user.UserID, judgeCode, err)
		ctrl.editContent(event.Interaction, userMessage(err))
		return
	}

	ctrl.challenges.store(challengeKey(event, judgeCode), challenge)
	_, err = ctrl.responder.EditResponse(event.Interaction, discord.BuildJudgeLinkInstructions(
		judgeCode.DisplayName(), challenge.Handle, challenge.Problem, services.LinkChallengeTTL, interactiontransport.JudgeLinkVerifyID(judgeCode)))
	if err != nil {
		ctrl.challenges.invalidate(challengeKey(event, judgeCode))
	}
}

func (ctrl *InteractionController) HandleVerifyLinkInteraction(event *discordgo.InteractionCreate) {
	if event == nil || event.Interaction == nil {
		return
	}

	component := event.MessageComponentData()
	judgeCode, err := interactiontransport.ParseJudgeLinkVerifyID(component.CustomID)
	if err != nil || component.ComponentType != discordgo.ButtonComponent {
		ctrl.responder.RespondPrivately(event.Interaction, messageInvalidVerifyBtn)
		return
	}

	if err := ctrl.responder.Respond(event.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseDeferredMessageUpdate}); err != nil {
		return
	}
	if !hasIdentifiedMember(event) {
		ctrl.responder.FollowupPrivately(event.Interaction, messageMemberRequired)
		return
	}

	key := challengeKey(event, judgeCode)
	challenge, found := ctrl.challenges.load(key)
	if !found {
		ctrl.responder.FollowupPrivately(event.Interaction, messageNoPendingLink)
		return
	}

	user := controllers_common.MapMemberToUser(event.Member)
	account, err := ctrl.services.JudgeAccount.CompleteLink(context.Background(), user, challenge)
	if err == nil {
		ctrl.challenges.invalidate(key)
		logger.Log.Infof("Linked judge account: user=%s judge=%s handle=%s", user.UserID, judgeCode, account.Handle)
		ctrl.responder.EditResponse(event.Interaction, discord.BuildJudgeLinked(judgeCode.DisplayName(), account.Handle))
		return
	}

	logger.Log.Warnf("Could not complete judge link: user=%s judge=%s error=%v", user.UserID, judgeCode, err)
	if _, expired := errors.AsType[*serviceerr.ValidationError](err); expired {
		ctrl.challenges.invalidate(key)
		ctrl.editContent(event.Interaction, messageLinkExpired)
		return
	}
	if _, claimed := errors.AsType[*serviceerr.ConflictError](err); claimed {
		ctrl.challenges.invalidate(key)
		ctrl.editContent(event.Interaction, userMessage(err))
		return
	}
	ctrl.responder.FollowupPrivately(event.Interaction, userMessage(err))
}

func (ctrl *InteractionController) HandleUnlinkInteraction(event *discordgo.InteractionCreate) {
	if event == nil || event.Interaction == nil {
		return
	}
	if !hasIdentifiedMember(event) {
		ctrl.responder.RespondPrivately(event.Interaction, messageMemberRequired)
		return
	}

	judgeCode, err := interactiontransport.ParseJudgeUnlinkOptions(event.ApplicationCommandData())
	if err != nil {
		ctrl.responder.RespondPrivately(event.Interaction, err.Error())
		return
	}

	if err := ctrl.services.JudgeAccount.Unlink(event.Member.User.ID, judgeCode); err != nil {
		logger.Log.Warnf("Could not unlink judge account: user=%s judge=%s error=%v", event.Member.User.ID, judgeCode, err)
		ctrl.responder.RespondPrivately(event.Interaction, userMessage(err))
		return
	}
	ctrl.responder.RespondPrivately(event.Interaction, fmt.Sprintf(messageUnlinkedFormat, judgeCode.DisplayName()))
}

func (ctrl *InteractionController) HandleWhoisInteraction(event *discordgo.InteractionCreate) {
	if event == nil || event.Interaction == nil {
		return
	}
	if !hasIdentifiedMember(event) {
		ctrl.responder.RespondPrivately(event.Interaction, messageMemberRequired)
		return
	}

	targetUserID, err := interactiontransport.ParseJudgeWhoisOptions(event.ApplicationCommandData())
	if err != nil {
		ctrl.responder.RespondPrivately(event.Interaction, err.Error())
		return
	}
	if targetUserID == "" {
		targetUserID = event.Member.User.ID
	}

	accounts, err := ctrl.services.JudgeAccount.GetAccounts(targetUserID)
	if err != nil {
		logger.Log.Errorf("Could not list judge accounts: user=%s error=%v", targetUserID, err)
		ctrl.responder.RespondPrivately(event.Interaction, userMessage(err))
		return
	}

	handles := make([]discord.JudgeHandle, len(accounts))
	for i, account := range accounts {
		handles[i] = discord.JudgeHandle{JudgeName: account.Judge.DisplayName(), Handle: account.Handle}
	}
	ctrl.responder.RespondPrivately(event.Interaction, discord.FormatJudgeWhois(targetUserID, handles))
}

func (ctrl *InteractionController) deferPrivately(interaction *discordgo.Interaction) error {
	return ctrl.responder.Respond(interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral},
	})
}

func (ctrl *InteractionController) editContent(interaction *discordgo.Interaction, content string) {
	noComponents := []discordgo.MessageComponent{}
	ctrl.responder.EditResponse(interaction, &discordgo.WebhookEdit{
		Content:         &content,
		Components:      &noComponents,
		AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}},
	})
}

func hasIdentifiedMember(event *discordgo.InteractionCreate) bool {
	return event.GuildID != "" && event.Member != nil && event.Member.User != nil && event.Member.User.ID != ""
}

func challengeKey(event *discordgo.InteractionCreate, judge service_model.JudgeCode) linkChallengeKey {
	return linkChallengeKey{guildID: event.GuildID, userID: event.Member.User.ID, judge: judge}
}

func userMessage(err error) string {
	var message string
	switch typed := err.(type) {
	case *serviceerr.ValidationError:
		message = typed.Message
	case *serviceerr.NotFoundInfoError:
		message = typed.Message
	case *serviceerr.ConflictError:
		message = typed.Message
	case *serviceerr.InternalError:
		message = typed.Message
	}
	if strings.TrimSpace(message) == "" {
		return messageInternal
	}
	return sentence(message)
}

func sentence(message string) string {
	first, size := utf8.DecodeRuneInString(message)
	message = string(unicode.ToUpper(first)) + message[size:]
	if !strings.HasSuffix(message, ".") {
		message += "."
	}
	return message
}
