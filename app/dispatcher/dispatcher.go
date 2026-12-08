package dispatcher

import (
	"strings"
	"time"

	"github.com/JorgeIba/Hurion/app/common"
	"github.com/JorgeIba/Hurion/app/logger"
	"github.com/Necroforger/dgwidgets"
	"github.com/bwmarrin/discordgo"
)

const (
	TIME_ACTIVE_PROBLEMS_LIST       = time.Minute * 2
	ConfirmationCommandFooterPrefix = "Command: "
)

//go:generate go tool mockgen -source=$GOFILE -destination=mock_dispatcher/mock_dispatcher.go -package=mock_dispatcher
type MessageSender interface {
	Send(msg MessageResponse)
}

// PanicReporter is told about every panic recovered by a handler or dispatcher.
type PanicReporter func(source string, recovered any)

type Dispatcher struct {
	Session *discordgo.Session
	Output  chan MessageResponse
	// PanicReporter, when set, is called with every panic safeDispatch recovers (in addition to logging it).
	PanicReporter PanicReporter
}

func NewDispatcher(session *discordgo.Session, bufferSize int) *Dispatcher {
	return &Dispatcher{
		Session: session,
		Output:  make(chan MessageResponse, bufferSize),
	}
}

func (d *Dispatcher) Start() {
	go func() {
		for response := range d.Output {
			d.safeDispatch(response)
		}
	}()
}

func (d *Dispatcher) safeDispatch(response MessageResponse) {
	defer func() {
		if r := recover(); r != nil {
			logger.Log.Errorf("Error dispatching message: %v\n", r)
			if d.PanicReporter != nil {
				d.PanicReporter("dispatcher", r)
			}
		}
	}()
	d.dispatch(response)
}

func (d *Dispatcher) Stop() {
	close(d.Output)
}

func (d *Dispatcher) dispatch(msg MessageResponse) {
	allowedMentions := resolveAllowedMentions(msg)

	switch msg.Type {
	case SimpleMessage:
		if _, err := d.Session.ChannelMessageSendComplex(msg.ChannelID, &discordgo.MessageSend{
			Content:         msg.Content,
			Components:      msg.Components,
			AllowedMentions: allowedMentions,
		}); err != nil {
			logger.Log.Errorf("Error sending simple message to channel %s: %v\n", msg.ChannelID, err)
		}

	case ReplyMessage:
		if _, err := d.Session.ChannelMessageSendComplex(msg.ChannelID, &discordgo.MessageSend{
			Content: msg.Content,
			Reference: &discordgo.MessageReference{
				MessageID: msg.ReplyTo,
				ChannelID: msg.ChannelID,
			},
			Components:      msg.Components,
			AllowedMentions: allowedMentions,
		}); err != nil {
			logger.Log.Errorf("Error sending reply to channel %s: %v\n", msg.ChannelID, err)
		}

	case EmbedMessage:
		if _, err := d.Session.ChannelMessageSendComplex(msg.ChannelID, &discordgo.MessageSend{
			Embed:           msg.Embed,
			Components:      msg.Components,
			AllowedMentions: allowedMentions,
		}); err != nil {
			logger.Log.Errorf("Error sending embed to channel %s: %v\n", msg.ChannelID, err)
		}

	case Reaction:
		botID := "@me"
		if d.Session.State != nil && d.Session.State.User != nil {
			botID = d.Session.State.User.ID
		}

		for _, r := range msg.ClearSpecificReactions {
			if err := d.Session.MessageReactionRemove(msg.ChannelID, msg.ReplyTo, r, botID); err != nil {
				logger.Log.Errorf("Error clearing bot reaction %s for message %s: %v\n", r, msg.ReplyTo, err)
			}
		}
		for _, r := range msg.Reactions {
			if err := d.Session.MessageReactionAdd(msg.ChannelID, msg.ReplyTo, r); err != nil {
				logger.Log.Errorf("Error adding reaction %s to message %s: %v\n", r, msg.ReplyTo, err)
			}
		}

	case FileMessage:
		if len(msg.Files) > 0 {
			if _, err := d.Session.ChannelMessageSendComplex(msg.ChannelID, &discordgo.MessageSend{
				Content:         msg.Content,
				Embeds:          msg.Embeds,
				Files:           msg.Files,
				Components:      msg.Components,
				AllowedMentions: allowedMentions,
			}); err != nil {
				logger.Log.Errorf("Error sending file message to channel %s: %v\n", msg.ChannelID, err)
			}
		}
	case PaginationEmbed:
		paginator := dgwidgets.NewPaginator(d.Session, msg.ChannelID)
		paginator.Add(msg.Embeds...)

		paginator.SetPageFooters()
		paginator.ColourWhenDone = 0xffff
		paginator.Widget.Timeout = TIME_ACTIVE_PROBLEMS_LIST
		go paginator.Spawn()

	case ConfirmationMessage:
		embed := &discordgo.MessageEmbed{
			Title:       "CONFIRMATION",
			Description: msg.Content,
			Color:       0xff6b35, // Orange
		}
		if len(msg.ConfirmationArgs) > 0 {
			embed.Footer = &discordgo.MessageEmbedFooter{
				Text: ConfirmationCommandFooterPrefix + strings.Join(msg.ConfirmationArgs, " "),
			}
		}

		sentMsg, err := d.Session.ChannelMessageSendComplex(msg.ChannelID, &discordgo.MessageSend{
			Embed: embed,
			Reference: &discordgo.MessageReference{
				MessageID: msg.ReplyTo,
				ChannelID: msg.ChannelID,
			},
			Components:      msg.Components,
			AllowedMentions: allowedMentions,
		})

		if err == nil {
			if err := d.Session.MessageReactionAdd(msg.ChannelID, sentMsg.ID, common.REACTION_THUMBS_UP); err != nil {
				logger.Log.Errorf("Error adding thumbs up reaction to message %s: %v\n", sentMsg.ID, err)
			}
			if err := d.Session.MessageReactionAdd(msg.ChannelID, sentMsg.ID, common.REACTION_THUMBS_DOWN); err != nil {
				logger.Log.Errorf("Error adding thumbs down reaction to message %s: %v\n", sentMsg.ID, err)
			}
		} else {
			logger.Log.Errorf("Error sending confirmation message to channel %s: %v\n", msg.ChannelID, err)
		}

	default:
		logger.Log.Warnf("Unknown message type: %v\n", msg.Type)
	}
}

func (d *Dispatcher) Send(msg MessageResponse) {
	d.Output <- msg
}

func resolveAllowedMentions(msg MessageResponse) *discordgo.MessageAllowedMentions {
	if msg.MentionPolicy == MentionPolicyCustom && msg.AllowedMentions != nil {
		return msg.AllowedMentions
	}

	switch msg.MentionPolicy {
	case MentionPolicyUsers:
		return &discordgo.MessageAllowedMentions{
			Parse: []discordgo.AllowedMentionType{discordgo.AllowedMentionTypeUsers},
		}
	case MentionPolicyAll:
		return &discordgo.MessageAllowedMentions{
			Parse: []discordgo.AllowedMentionType{
				discordgo.AllowedMentionTypeUsers,
				discordgo.AllowedMentionTypeRoles,
				discordgo.AllowedMentionTypeEveryone,
			},
		}
	}

	return &discordgo.MessageAllowedMentions{
		Parse: []discordgo.AllowedMentionType{},
	}
}

func MakeSimpleMessage(channelID, message string) MessageResponse {
	return MessageResponse{
		Type:      SimpleMessage,
		ChannelID: channelID,
		Content:   message,
	}
}

func MakeConfirmationMessage(channelID, replyToMessageID, warningMessage string) MessageResponse {
	return MakeConfirmationMessageWithArgs(channelID, replyToMessageID, warningMessage, nil)
}

func MakeConfirmationMessageWithArgs(channelID, replyToMessageID, warningMessage string, confirmationArgs []string) MessageResponse {
	args := append([]string{}, confirmationArgs...)
	return MessageResponse{
		Type:             ConfirmationMessage,
		ChannelID:        channelID,
		ReplyTo:          replyToMessageID,
		Content:          warningMessage,
		ConfirmationArgs: args,
	}
}

func MakeFileMessage(channelID, message string, files []*discordgo.File) MessageResponse {
	return MessageResponse{
		Type:      FileMessage,
		ChannelID: channelID,
		Content:   message,
		Files:     files,
	}
}

func MakeEmbedMessage(channelID string, embed *discordgo.MessageEmbed) MessageResponse {
	return MessageResponse{
		Type:      EmbedMessage,
		ChannelID: channelID,
		Embed:     embed,
	}
}
