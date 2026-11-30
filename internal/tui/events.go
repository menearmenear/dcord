package tui

import (
	"time"

	"dcord/internal/discord"
	"github.com/bwmarrin/discordgo"
	tea "github.com/charmbracelet/bubbletea"
)

// MessageCreateMsg is a live MESSAGE_CREATE.
type MessageCreateMsg struct{ Message *discordgo.Message }

// MessageUpdateMsg is a live MESSAGE_UPDATE.
type MessageUpdateMsg struct{ Message *discordgo.Message }

// MessageDeleteMsg is a live MESSAGE_DELETE.
type MessageDeleteMsg struct {
	MessageID string
	ChannelID string
}

// ReadStatesMsg carries fresh read states from a READY event.
type ReadStatesMsg struct{ States map[string]discord.ReadState }

// AckEventMsg carries a MESSAGE_ACK from another client.
type AckEventMsg struct{ Event *discord.AckEvent }

// ConnectionMsg reports gateway connectivity changes.
type ConnectionMsg struct {
	Connected bool
	Err       error
}

type messagesLoadedMsg struct {
	seq       int
	channelID string
	messages  []*discordgo.Message
	aroundID  string
	err       error
}

type olderMessagesLoadedMsg struct {
	seq       int
	channelID string
	beforeID  string
	messages  []*discordgo.Message
	err       error
}

type mentionsLoadedMsg struct {
	messages []*discordgo.Message
	err      error
}

type sendResultMsg struct {
	channelID string
	content   string
	message   *discordgo.Message
	err       error
}

type ackResultMsg struct {
	channelID string
	messageID string
	err       error
}

func waitForEvent(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

func timeout(d time.Duration) time.Duration { return d }
