package dispatcher

import (
	"errors"
	"net/http"

	"github.com/bwmarrin/discordgo"
)

const threadAutoArchiveOneWeek = 10080 // minutes

// ChannelPublisher delivers channel messages synchronously, unlike the fire-and-forget
// Dispatcher, so callers get the created message and thread IDs back.
// Threads are channels: send into one with SendMessage(threadID, ...).
type ChannelPublisher interface {
	SendMessage(channelID string, msg *discordgo.MessageSend) (string, error)
	StartThread(channelID, messageID, name string) (string, error)
	EditMessage(channelID, messageID string, embed *discordgo.MessageEmbed) error
	ArchiveThread(threadID string) error
}

type DiscordChannelPublisher struct {
	session *discordgo.Session
}

func NewDiscordChannelPublisher(session *discordgo.Session) *DiscordChannelPublisher {
	return &DiscordChannelPublisher{session: session}
}

func (p *DiscordChannelPublisher) SendMessage(channelID string, msg *discordgo.MessageSend) (string, error) {
	m, err := p.session.ChannelMessageSendComplex(channelID, msg)
	if err != nil {
		return "", err
	}
	return m.ID, nil
}

func (p *DiscordChannelPublisher) StartThread(channelID, messageID, name string) (string, error) {
	ch, err := p.session.MessageThreadStartComplex(channelID, messageID, &discordgo.ThreadStart{
		Name:                name,
		AutoArchiveDuration: threadAutoArchiveOneWeek,
	})
	if err != nil {
		return "", err
	}
	return ch.ID, nil
}

func (p *DiscordChannelPublisher) EditMessage(channelID, messageID string, embed *discordgo.MessageEmbed) error {
	_, err := p.session.ChannelMessageEditComplex(discordgo.NewMessageEdit(channelID, messageID).SetEmbed(embed))
	return err
}

func (p *DiscordChannelPublisher) ArchiveThread(threadID string) error {
	archived := true
	_, err := p.session.ChannelEditComplex(threadID, &discordgo.ChannelEdit{Archived: &archived})
	return err
}

// IsPermanentPublishError reports whether retrying cannot help: Discord rejected the
// request itself (4xx, e.g. 403 missing permission, 404 unknown channel or message).
// 429 and 5xx, network errors and timeouts are transient.
func IsPermanentPublishError(err error) bool {
	var restErr *discordgo.RESTError
	if !errors.As(err, &restErr) || restErr.Response == nil {
		return false
	}
	code := restErr.Response.StatusCode
	return code >= 400 && code < 500 && code != http.StatusTooManyRequests
}
