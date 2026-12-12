package general

import (
	"errors"
	"strings"

	"github.com/JorgeIba/Hurion/app/bot/discordcommands"
	"github.com/JorgeIba/Hurion/app/customerr/serviceerr"
	"github.com/JorgeIba/Hurion/app/dispatcher"
	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/JorgeIba/Hurion/app/services"
	"github.com/bwmarrin/discordgo"
)

// GitHubInteractionController handles /github. Every reply is private.
type GitHubInteractionController struct {
	services  *services.Services
	responder dispatcher.InteractionResponder
}

func NewGitHubInteractionController(svcs *services.Services, responder dispatcher.InteractionResponder) *GitHubInteractionController {
	return &GitHubInteractionController{services: svcs, responder: responder}
}

func (ctrl *GitHubInteractionController) HandleLinkInteraction(event *discordgo.InteractionCreate) {
	actorID, options, ok := ctrl.begin(event)
	if !ok {
		return
	}
	target := targetUser(actorID, options)
	login := strings.TrimSpace(options[discordcommands.GitHubLoginOptionName])
	if err := ctrl.services.GitHub.Link(services.UserActor(actorID), target, login); err != nil {
		ctrl.replyError(event, "link", err)
		return
	}
	logger.Log.Infof("Linked GitHub login: actor=%s user=%s login=%s", actorID, target, login)
	// The login passed validation, so it is safe inside backticks.
	if target == actorID {
		ctrl.responder.RespondPrivately(event.Interaction, "Linked GitHub login `"+login+"`. PR review requests will ping you.")
		return
	}
	ctrl.responder.RespondPrivately(event.Interaction, "Linked GitHub login `"+login+"` to <@"+target+">.")
}

func (ctrl *GitHubInteractionController) HandleUnlinkInteraction(event *discordgo.InteractionCreate) {
	actorID, options, ok := ctrl.begin(event)
	if !ok {
		return
	}
	target := targetUser(actorID, options)
	removed, err := ctrl.services.GitHub.Unlink(services.UserActor(actorID), target)
	switch {
	case err != nil:
		ctrl.replyError(event, "unlink", err)
	case !removed:
		ctrl.responder.RespondPrivately(event.Interaction, "No GitHub login was linked.")
	case target == actorID:
		ctrl.responder.RespondPrivately(event.Interaction, "Your GitHub login was unlinked.")
	default:
		ctrl.responder.RespondPrivately(event.Interaction, "Unlinked the GitHub login of <@"+target+">.")
	}
}

func (ctrl *GitHubInteractionController) HandleWhoamiInteraction(event *discordgo.InteractionCreate) {
	actorID, _, ok := ctrl.begin(event)
	if !ok {
		return
	}
	login, err := ctrl.services.GitHub.Login(actorID)
	switch {
	case err != nil:
		ctrl.replyError(event, "whoami", err)
	case login == "":
		ctrl.responder.RespondPrivately(event.Interaction, "You have not linked a GitHub login. Use `/github link`.")
	default:
		ctrl.responder.RespondPrivately(event.Interaction, "Your GitHub login is `"+login+"`.")
	}
}

// begin returns the actor and the subcommand's option values; ok is false after a reply.
func (ctrl *GitHubInteractionController) begin(event *discordgo.InteractionCreate) (actorID string, options map[string]string, ok bool) {
	if event == nil || event.Interaction == nil {
		return "", nil, false
	}
	if event.Member == nil || event.Member.User == nil || event.Member.User.ID == "" {
		ctrl.responder.RespondPrivately(event.Interaction, "GitHub commands require an identified server member.")
		return "", nil, false
	}
	options = map[string]string{}
	if data := event.ApplicationCommandData(); len(data.Options) == 1 && data.Options[0] != nil {
		for _, option := range data.Options[0].Options {
			if option == nil {
				continue
			}
			if value, isString := option.Value.(string); isString {
				options[option.Name] = value
			}
		}
	}
	return event.Member.User.ID, options, true
}

func targetUser(actorID string, options map[string]string) string {
	if user := options[discordcommands.GitHubUserOptionName]; user != "" {
		return user
	}
	return actorID
}

func (ctrl *GitHubInteractionController) replyError(event *discordgo.InteractionCreate, action string, err error) {
	logger.Log.Errorf("GitHub %s failed: actor=%s error=%v", action, event.Member.User.ID, err)
	message := "Something went wrong. Try again later."
	if e, ok := errors.AsType[*serviceerr.ValidationError](err); ok {
		message = e.Message
	} else if e, ok := errors.AsType[*serviceerr.ConflictError](err); ok {
		message = e.Message
	} else if _, ok := errors.AsType[*serviceerr.PermissionDeniedError](err); ok {
		message = "Only admins can link or unlink another user."
	}
	ctrl.responder.RespondPrivately(event.Interaction, message)
}
