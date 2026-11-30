// Package discord wraps the parts of discordgo dcord needs.
package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

const userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) discord/1.0.171 Chrome/128.0.6613.186 Electron/32.2.7 Safari/537.36"

// ReadState is the unread/mention state of a channel.
type ReadState struct {
	ChannelID     string
	MentionCount  int
	LastMessageID string
}

// Client is an authenticated Discord user session.
type Client struct {
	*discordgo.Session

	mu         sync.RWMutex
	ready      *discordgo.Ready
	me         *discordgo.User
	readStates map[string]*ReadState
}

// New prepares a session without connecting.
func New(token string) (*Client, error) {
	if token == "" {
		return nil, errors.New("empty token")
	}
	dg, err := discordgo.New(token)
	if err != nil {
		return nil, err
	}
	dg.UserAgent = userAgent
	dg.LogLevel = -1 // keep the terminal clean; errors surface through the API
	dg.Identify.Intents = discordgo.IntentsAll
	dg.Identify.Compress = true
	dg.Identify.LargeThreshold = 250
	dg.Identify.Properties.OS = "Linux"
	dg.Identify.Properties.Browser = "Discord Client"
	dg.Identify.Properties.Device = ""
	dg.State.MaxMessageCount = 0

	c := &Client{Session: dg, readStates: map[string]*ReadState{}}
	return c, nil
}

// Connect opens the gateway and waits for READY.
func (c *Client) Connect(ctx context.Context) error {
	readyCh := make(chan *discordgo.Ready, 1)
	readCh := make(chan map[string]*ReadState, 1)

	c.AddHandler(func(s *discordgo.Session, r *discordgo.Ready) {
		c.mu.Lock()
		c.ready = r
		c.me = r.User
		c.mu.Unlock()
		select {
		case readyCh <- r:
		default:
		}
	})

	c.AddHandler(func(s *discordgo.Session, e *discordgo.Event) {
		if e.Type != "READY" {
			return
		}
		states, err := ParseReadStates(e.RawData)
		if err != nil {
			return
		}
		c.mu.Lock()
		c.readStates = states
		c.mu.Unlock()
		select {
		case readCh <- states:
		default:
		}
	})

	openErr := make(chan error, 1)
	go func() {
		openErr <- c.Open()
	}()

	select {
	case err := <-openErr:
		if err != nil {
			return fmt.Errorf("gateway connect: %w", err)
		}
	case <-ctx.Done():
		_ = c.Close()
		return ctx.Err()
	}

	select {
	case r := <-readyCh:
		c.mu.Lock()
		c.ready = r
		c.me = r.User
		c.mu.Unlock()
	case err := <-openErr:
		if err != nil {
			return fmt.Errorf("gateway connect: %w", err)
		}
		return errors.New("gateway closed before READY")
	case <-ctx.Done():
		_ = c.Close()
		return ctx.Err()
	}

	// READY and the raw event carrying read_state are dispatched back to back.
	// Wait briefly for the raw one, but do not fail if Discord omits it.
	select {
	case <-readCh:
	case <-time.After(2 * time.Second):
	}

	return nil
}

// Ready returns the latest READY payload.
func (c *Client) Ready() *discordgo.Ready {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ready
}

// Me returns the logged-in user.
func (c *Client) Me() *discordgo.User {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.me
}

// ReadStates returns a copy of the read-state map.
func (c *Client) ReadStates() map[string]ReadState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make(map[string]ReadState, len(c.readStates))
	for k, v := range c.readStates {
		out[k] = *v
	}
	return out
}

// ParseReadStates extracts read_state from a READY event payload.
func ParseReadStates(raw json.RawMessage) (map[string]*ReadState, error) {
	var extra struct {
		ReadState []struct {
			ID            string `json:"id"`
			MentionCount  int    `json:"mention_count"`
			LastMessageID string `json:"last_message_id"`
		} `json:"read_state"`
	}
	if err := json.Unmarshal(raw, &extra); err != nil {
		return nil, err
	}
	out := make(map[string]*ReadState, len(extra.ReadState))
	for _, rs := range extra.ReadState {
		if rs.ID == "" {
			continue
		}
		out[rs.ID] = &ReadState{
			ChannelID:     rs.ID,
			MentionCount:  rs.MentionCount,
			LastMessageID: rs.LastMessageID,
		}
	}
	return out, nil
}

// AckEvent is a MESSAGE_ACK gateway event.
type AckEvent struct {
	ChannelID    string `json:"channel_id"`
	MessageID    string `json:"message_id"`
	MentionCount int    `json:"mention_count"`
	LastViewed   int64  `json:"last_viewed"`
}

// ParseAck extracts a MESSAGE_ACK event.
func ParseAck(e *discordgo.Event) (*AckEvent, bool) {
	if e.Type != "MESSAGE_ACK" {
		return nil, false
	}
	var a AckEvent
	if err := json.Unmarshal(e.RawData, &a); err != nil || a.ChannelID == "" {
		return nil, false
	}
	return &a, true
}

// UserMentions returns recent mentions for the logged-in user.
func (c *Client) UserMentions(ctx context.Context, limit int) ([]*discordgo.Message, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	url := fmt.Sprintf("https://discord.com/api/v9/users/@me/mentions?limit=%d", limit)
	b, err := c.Request("GET", url, nil, discordgo.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	var msgs []*discordgo.Message
	if err := json.Unmarshal(b, &msgs); err != nil {
		return nil, fmt.Errorf("decode mentions: %w", err)
	}
	return msgs, nil
}

// Messages fetches channel messages. Empty cursor fields are omitted.
func (c *Client) Messages(ctx context.Context, channelID string, limit int, before, after, around string) ([]*discordgo.Message, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return c.ChannelMessages(channelID, limit, before, after, around, discordgo.WithContext(ctx))
}

// Send sends a plain text message.
func (c *Client) Send(ctx context.Context, channelID, content string) (*discordgo.Message, error) {
	return c.ChannelMessageSend(channelID, content, discordgo.WithContext(ctx))
}

// Ack marks a channel read up to messageID.
func (c *Client) Ack(ctx context.Context, channelID, messageID string) error {
	if channelID == "" || messageID == "" {
		return errors.New("missing channel or message id")
	}
	url := fmt.Sprintf("https://discord.com/api/v9/channels/%s/messages/%s/ack", channelID, messageID)
	body := map[string]any{"last_viewed": time.Now().UnixMilli()}
	_, err := c.Request(http.MethodPost, url, body, discordgo.WithContext(ctx))
	return err
}
