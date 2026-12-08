package dispatcher

import (
	"strings"

	"github.com/JorgeIba/Hurion/app/common"
	"github.com/bwmarrin/discordgo"
)

// Event kinds. They map 1:1 to MessageType, with "unknown" as the fallback.
const (
	EventKindMessage      = "message"
	EventKindReply        = "reply"
	EventKindEmbed        = "embed"
	EventKindReaction     = "reaction"
	EventKindFile         = "file"
	EventKindPagination   = "pagination"
	EventKindConfirmation = "confirmation"
	EventKindUnknown      = "unknown"
)

// EventKinds returns every kind an expectation may select on.
func EventKinds() []string {
	return []string{
		EventKindMessage,
		EventKindReply,
		EventKindEmbed,
		EventKindReaction,
		EventKindFile,
		EventKindPagination,
		EventKindConfirmation,
	}
}

// OutputEvent is one unit of bot output as seen at Hurion's boundary.
// One event per MessageResponse handed to a MessageSender.
type OutputEvent struct {
	Kind             string           `json:"kind"`
	ChannelID        string           `json:"channel_id,omitempty"`
	Target           string           `json:"target,omitempty"`     // MessageResponse.ReplyTo: the message the output replies or reacts to
	MessageID        string           `json:"message_id,omitempty"` // ID of the stored message created (unused until a fake client exists)
	Content          string           `json:"content,omitempty"`
	Embeds           []EventEmbed     `json:"embeds,omitempty"` // Embed (if set) followed by Embeds, in order
	Components       []EventComponent `json:"components,omitempty"`
	Reactions        []string         `json:"reactions,omitempty"` // added
	Removed          []string         `json:"removed,omitempty"`   // cleared (ClearSpecificReactions)
	Files            []string         `json:"files,omitempty"`     // file names
	ConfirmationArgs []string         `json:"confirmation_args,omitempty"`

	// Reserved for interaction events.
	ResponseType string `json:"response_type,omitempty"`
	Ephemeral    bool   `json:"ephemeral,omitempty"`
}

// EventEmbed is the comparable subset of a Discord embed.
type EventEmbed struct {
	Title       string            `json:"title,omitempty"`
	Description string            `json:"description,omitempty"`
	Footer      string            `json:"footer,omitempty"`
	Fields      []EventEmbedField `json:"fields,omitempty"`
}

// EventEmbedField is one name/value pair of an embed.
type EventEmbedField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// EventComponent is a flattened button or select menu.
type EventComponent struct {
	Type     string `json:"type"`
	Label    string `json:"label,omitempty"`
	CustomID string `json:"custom_id,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

func eventKind(t MessageType) string {
	switch t {
	case SimpleMessage:
		return EventKindMessage
	case ReplyMessage:
		return EventKindReply
	case EmbedMessage:
		return EventKindEmbed
	case Reaction:
		return EventKindReaction
	case FileMessage:
		return EventKindFile
	case PaginationEmbed:
		return EventKindPagination
	case ConfirmationMessage:
		return EventKindConfirmation
	default:
		return EventKindUnknown
	}
}

// EventFromMessageResponse is the single rule that folds a MessageResponse into an event.
// A confirmation's thumbs up/down reactions are part of its single event, matching what the
// Dispatcher always adds after a successful send.
func EventFromMessageResponse(msg MessageResponse) OutputEvent {
	ev := OutputEvent{
		Kind:             eventKind(msg.Type),
		ChannelID:        msg.ChannelID,
		Target:           msg.ReplyTo,
		Content:          msg.Content,
		Reactions:        copyStrings(msg.Reactions),
		Removed:          copyStrings(msg.ClearSpecificReactions),
		ConfirmationArgs: copyStrings(msg.ConfirmationArgs),
		Components:       flattenComponents(msg.Components),
	}

	if msg.Embed != nil {
		ev.Embeds = append(ev.Embeds, foldEmbed(msg.Embed))
	}
	for _, embed := range msg.Embeds {
		if embed != nil {
			ev.Embeds = append(ev.Embeds, foldEmbed(embed))
		}
	}
	for _, file := range msg.Files {
		if file != nil {
			ev.Files = append(ev.Files, file.Name)
		}
	}

	if msg.Type == ConfirmationMessage {
		ev.Reactions = append(ev.Reactions, common.REACTION_THUMBS_UP, common.REACTION_THUMBS_DOWN)
	}
	return ev
}

// Text is every human-visible string of the event joined by newlines. Expectations match against it.
func (e OutputEvent) Text() string {
	parts := make([]string, 0, 8)
	add := func(s string) {
		if s != "" {
			parts = append(parts, s)
		}
	}

	add(e.Content)
	for _, embed := range e.Embeds {
		add(embed.Title)
		add(embed.Description)
		for _, field := range embed.Fields {
			add(field.Name)
			add(field.Value)
		}
		add(embed.Footer)
	}
	for _, component := range e.Components {
		add(component.Label)
	}
	for _, name := range e.Files {
		add(name)
	}
	return strings.Join(parts, "\n")
}

func foldEmbed(embed *discordgo.MessageEmbed) EventEmbed {
	out := EventEmbed{Title: embed.Title, Description: embed.Description}
	if embed.Footer != nil {
		out.Footer = embed.Footer.Text
	}
	for _, field := range embed.Fields {
		if field != nil {
			out.Fields = append(out.Fields, EventEmbedField{Name: field.Name, Value: field.Value})
		}
	}
	return out
}

func flattenComponents(components []discordgo.MessageComponent) []EventComponent {
	var out []EventComponent
	for _, component := range components {
		switch c := component.(type) {
		case discordgo.ActionsRow:
			out = append(out, flattenComponents(c.Components)...)
		case *discordgo.ActionsRow:
			if c != nil {
				out = append(out, flattenComponents(c.Components)...)
			}
		case discordgo.Button:
			out = append(out, EventComponent{Type: "button", Label: c.Label, CustomID: c.CustomID, Disabled: c.Disabled})
		case *discordgo.Button:
			if c != nil {
				out = append(out, EventComponent{Type: "button", Label: c.Label, CustomID: c.CustomID, Disabled: c.Disabled})
			}
		case discordgo.SelectMenu:
			out = append(out, EventComponent{Type: "select", Label: c.Placeholder, CustomID: c.CustomID, Disabled: c.Disabled})
		case *discordgo.SelectMenu:
			if c != nil {
				out = append(out, EventComponent{Type: "select", Label: c.Placeholder, CustomID: c.CustomID, Disabled: c.Disabled})
			}
		}
	}
	return out
}

func copyStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return append([]string(nil), in...)
}
