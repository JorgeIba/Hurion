package dispatcher

import (
	"fmt"
	"io"
	"strings"

	"github.com/JorgeIba/Hurion/app/logger"
)

// ConsoleMessageSender is used in offline and script modes to prevent
// sending messages to the real Discord API. It prints outputs to the given writer.
type ConsoleMessageSender struct {
	out io.Writer
}

func NewConsoleMessageSender(out io.Writer) *ConsoleMessageSender {
	return &ConsoleMessageSender{out: out}
}

func (c *ConsoleMessageSender) Send(msg MessageResponse) {
	out := c.out
	switch msg.Type {
	case SimpleMessage:
		fmt.Fprintf(out, "[BOT MESSAGE -> #%s]: %s\n", msg.ChannelID, msg.Content)
	case ReplyMessage:
		fmt.Fprintf(out, "[BOT REPLY -> msg:%s in #%s]: %s\n", msg.ReplyTo, msg.ChannelID, msg.Content)
	case EmbedMessage:
		title := "Embed"
		desc := ""
		if msg.Embed != nil {
			if msg.Embed.Title != "" {
				title = msg.Embed.Title
			}
			desc = msg.Embed.Description
		}
		fmt.Fprintf(out, "[BOT EMBED -> #%s]: [%s] %s\n", msg.ChannelID, title, desc)
	case Reaction:
		fmt.Fprintf(out, "[BOT REACTION -> msg:%s in #%s]: +%v / -%v\n",
			msg.ReplyTo, msg.ChannelID, msg.Reactions, msg.ClearSpecificReactions)
	case FileMessage:
		var fileNames []string
		for _, f := range msg.Files {
			fileNames = append(fileNames, f.Name)
		}
		fmt.Fprintf(out, "[BOT FILE -> #%s]: %d files attached (%s)\n", msg.ChannelID, len(msg.Files), strings.Join(fileNames, ", "))
	case PaginationEmbed:
		fmt.Fprintf(out, "[BOT PAGINATION -> #%s]: Pagination embed sent\n", msg.ChannelID)
	case ConfirmationMessage:
		fmt.Fprintf(out, "[BOT CONFIRMATION -> msg:%s in #%s]: %s | Args: %s\n",
			msg.ReplyTo, msg.ChannelID, msg.Content, strings.Join(msg.ConfirmationArgs, " "))
	default:
		logger.Log.Warnf("ConsoleMessageSender: Unknown message type: %v\n", msg.Type)
	}
}
