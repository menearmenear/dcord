package tui

import (
	"context"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	tea "github.com/charmbracelet/bubbletea"
)

// Update handles all messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case messagesLoadedMsg:
		return m.onMessagesLoaded(msg)

	case olderMessagesLoadedMsg:
		return m.onOlderLoaded(msg)

	case mentionsLoadedMsg:
		m.loadingMentions = false
		if msg.err != nil {
			m.setStatus("mentions: "+msg.err.Error(), true)
			return m, nil
		}
		m.mentions = m.enrichMentions(msg.messages)
		m.mentionIdx = 0
		return m, nil

	case sendResultMsg:
		if msg.err != nil {
			m.setStatus("send failed: "+msg.err.Error(), true)
			if strings.TrimSpace(m.composer.Value()) == "" {
				m.composer.SetValue(msg.content)
			}
			return m, nil
		}
		m.setStatus("sent", false)
		if msg.message != nil && msg.channelID == m.currentChannelID() {
			m.addMessage(msg.message)
			m.refreshViewport()
			m.viewport.GotoBottom()
		}
		return m, nil

	case ackResultMsg:
		if msg.err != nil {
			m.setStatus("mark read failed: "+msg.err.Error(), true)
			return m, nil
		}
		rs := m.readStates[msg.channelID]
		rs.ChannelID = msg.channelID
		rs.MentionCount = 0
		rs.LastMessageID = msg.messageID
		m.readStates[msg.channelID] = rs
		m.computeReadCounts()
		m.setStatus("marked read", false)
		return m, nil

	case MessageCreateMsg:
		m.onMessageCreate(msg.Message)
		return m, waitForEvent(m.events)

	case MessageUpdateMsg:
		m.onMessageUpdate(msg.Message)
		return m, waitForEvent(m.events)

	case MessageDeleteMsg:
		m.onMessageDelete(msg.MessageID, msg.ChannelID)
		return m, waitForEvent(m.events)

	case ReadStatesMsg:
		if msg.States != nil {
			m.readStates = msg.States
			m.computeReadCounts()
		}
		return m, waitForEvent(m.events)

	case AckEventMsg:
		if msg.Event != nil {
			rs := m.readStates[msg.Event.ChannelID]
			rs.ChannelID = msg.Event.ChannelID
			rs.LastMessageID = msg.Event.MessageID
			if msg.Event.MentionCount > 0 {
				rs.MentionCount = msg.Event.MentionCount
			} else {
				rs.MentionCount = 0
			}
			m.readStates[msg.Event.ChannelID] = rs
			m.computeReadCounts()
		}
		return m, waitForEvent(m.events)

	case ConnectionMsg:
		if msg.Connected {
			m.connected = true
			m.setStatus("reconnected", false)
		} else {
			m.connected = false
			s := "disconnected; reconnecting..."
			if msg.Err != nil {
				s = "disconnected: " + msg.Err.Error()
			}
			m.setStatus(s, true)
		}
		return m, waitForEvent(m.events)

	case nil:
		return m, nil
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.showHelp {
		switch key {
		case "?", "esc", "q":
			m.showHelp = false
		}
		return m, nil
	}
	if m.composing {
		switch key {
		case "esc":
			m.composing = false
			m.composer.Blur()
			return m, nil
		case "enter":
			return m, m.send()
		}
		var cmd tea.Cmd
		m.composer, cmd = m.composer.Update(msg)
		return m, cmd
	}
	if key == "q" {
		return m, tea.Quit
	}
	if key == "?" {
		m.showHelp = true
		return m, nil
	}
	if key == "m" {
		return m, m.openMentions(false)
	}
	if key == "tab" {
		m.cycleFocus(1)
		return m, nil
	}
	if key == "shift+tab" {
		m.cycleFocus(-1)
		return m, nil
	}
	if m.mode == ModeMentions {
		if m.focus == FocusGuilds {
			return m.handleGuildKey(key)
		}
		return m.handleMentionKey(key)
	}
	switch m.focus {
	case FocusGuilds:
		return m.handleGuildKey(key)
	case FocusChannels:
		return m.handleChannelKey(key)
	case FocusMessages:
		return m.handleMessagesKey(key)
	}
	return m, nil
}

func (m *Model) handleGuildKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "j", "down":
		if m.guildIdx < len(m.guilds)-1 {
			m.guildIdx++
			m.buildChannels()
		}
	case "k", "up":
		if m.guildIdx > 0 {
			m.guildIdx--
			m.buildChannels()
		}
	case "g":
		m.guildIdx = 0
		m.buildChannels()
	case "G":
		m.guildIdx = len(m.guilds) - 1
		m.buildChannels()
	case "l", "right", "enter":
		return m, m.activateGuild()
	}
	return m, nil
}

func (m *Model) activateGuild() tea.Cmd {
	g := m.guild()
	if g == nil {
		return nil
	}
	if g.Kind == guildMentions {
		return m.openMentions(true)
	}
	m.mode = ModeChannels
	m.focus = FocusChannels
	m.buildChannels()
	if ch := m.channel(); ch != nil {
		m.channelIdx = 0
		m.focus = FocusChannels
		m.layout()
		return m.loadMessages(ch.ID, "")
	}
	m.setStatus("no readable text channels", true)
	m.focus = FocusGuilds
	return nil
}

func (m *Model) handleChannelKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "j", "down":
		if m.channelIdx < len(m.channels)-1 {
			m.channelIdx++
			m.updateComposerPlaceholder()
		}
	case "k", "up":
		if m.channelIdx > 0 {
			m.channelIdx--
			m.updateComposerPlaceholder()
		}
	case "g":
		m.channelIdx = 0
		m.updateComposerPlaceholder()
	case "G":
		if len(m.channels) > 0 {
			m.channelIdx = len(m.channels) - 1
			m.updateComposerPlaceholder()
		}
	case "h", "left":
		m.focus = FocusGuilds
	case "l", "right", "enter":
		ch := m.channel()
		if ch == nil {
			return m, nil
		}
		m.focus = FocusMessages
		m.layout()
		return m, m.loadMessages(ch.ID, "")
	}
	return m, nil
}

func (m *Model) handleMessagesKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "j", "down":
		m.viewport.LineDown(1)
	case "k", "up":
		if m.viewport.AtTop() {
			return m, m.loadOlder()
		}
		m.viewport.LineUp(1)
	case "pgup":
		if m.viewport.AtTop() {
			return m, m.loadOlder()
		}
		m.viewport.PageUp()
	case "pgdown":
		m.viewport.PageDown()
	case "ctrl+u":
		if m.viewport.AtTop() {
			return m, m.loadOlder()
		}
		m.viewport.HalfPageUp()
	case "ctrl+d":
		m.viewport.HalfPageDown()
	case "g":
		m.viewport.GotoTop()
		return m, m.loadOlder()
	case "G":
		m.viewport.GotoBottom()
	case "i", "enter":
		m.composing = true
		cmd := m.composer.Focus()
		return m, cmd
	case "a":
		return m, m.ackCurrent()
	case "r":
		if ch := m.channel(); ch != nil {
			m.setStatus("refreshing...", false)
			return m, m.loadMessages(ch.ID, "")
		}
	case "esc":
		if m.highlightID != "" {
			m.highlightID = ""
			m.refreshViewport()
		}
	case "h", "left":
		m.focus = FocusChannels
	}
	return m, nil
}

func (m *Model) handleMentionKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "j", "down":
		if m.mentionIdx < len(m.mentions)-1 {
			m.mentionIdx++
		}
	case "k", "up":
		if m.mentionIdx > 0 {
			m.mentionIdx--
		}
	case "g":
		m.mentionIdx = 0
	case "G":
		if len(m.mentions) > 0 {
			m.mentionIdx = len(m.mentions) - 1
		}
	case "enter":
		return m, m.jumpToMention(m.mentionIdx)
	case "r":
		m.setStatus("refreshing mentions...", false)
		return m, m.loadMentions()
	case "a":
		if m.mentionIdx >= 0 && m.mentionIdx < len(m.mentions) {
			item := m.mentions[m.mentionIdx]
			return m, m.ack(item.ChannelID, item.Message.ID)
		}
	case "esc":
		return m, m.closeMentions()
	}
	return m, nil
}

func (m *Model) cycleFocus(dir int) {
	if m.mode == ModeMentions {
		if m.focus == FocusMentions {
			m.focus = FocusGuilds
		} else {
			m.focus = FocusMentions
		}
		return
	}
	order := []Focus{FocusGuilds, FocusChannels, FocusMessages}
	idx := 0
	for i, f := range order {
		if f == m.focus {
			idx = i
			break
		}
	}
	for i := 0; i < 3; i++ {
		idx = (idx + dir + 3) % 3
		if order[idx] == FocusChannels && len(m.channels) == 0 {
			continue
		}
		if order[idx] == FocusGuilds && m.guildW == 0 {
			continue
		}
		m.focus = order[idx]
		return
	}
}

func (m *Model) send() tea.Cmd {
	content := strings.TrimRight(m.composer.Value(), "\n")
	if strings.TrimSpace(content) == "" {
		return nil
	}
	ch := m.channel()
	if ch == nil {
		m.setStatus("no channel selected", true)
		return nil
	}
	channelID := ch.ID
	m.composer.Reset()
	m.setStatus("sending...", false)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		msg, err := m.client.Send(ctx, channelID, content)
		return sendResultMsg{channelID: channelID, content: content, message: msg, err: err}
	}
}

func (m *Model) ackCurrent() tea.Cmd {
	ch := m.channel()
	if ch == nil {
		return nil
	}
	msgID := ch.Channel.LastMessageID
	if len(m.messages) > 0 {
		msgID = m.messages[len(m.messages)-1].ID
	}
	if msgID == "" {
		m.setStatus("nothing to mark read", true)
		return nil
	}
	return m.ack(ch.ID, msgID)
}

func (m *Model) ack(channelID, messageID string) tea.Cmd {
	m.setStatus("marking read...", false)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := m.client.Ack(ctx, channelID, messageID)
		return ackResultMsg{channelID: channelID, messageID: messageID, err: err}
	}
}

func (m *Model) onMessagesLoaded(msg messagesLoadedMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.requestSeq {
		return m, nil
	}
	m.loadingMsgs = false
	if msg.err != nil {
		m.setStatus("messages: "+msg.err.Error(), true)
		m.refreshViewport()
		return m, nil
	}
	if msg.channelID != m.currentChannelID() {
		return m, nil
	}
	m.messages = msg.messages
	m.hasMore = len(msg.messages) >= 50
	if len(msg.messages) > 0 {
		m.oldestID = msg.messages[0].ID
	}
	m.refreshViewport()
	if msg.aroundID != "" {
		m.scrollToMessage(msg.aroundID)
	} else {
		m.viewport.GotoBottom()
	}
	return m, nil
}

func (m *Model) onOlderLoaded(msg olderMessagesLoadedMsg) (tea.Model, tea.Cmd) {
	m.loadingOlder = false
	if msg.seq != m.requestSeq {
		return m, nil
	}
	if msg.err != nil {
		m.setStatus("older messages: "+msg.err.Error(), true)
		return m, nil
	}
	if msg.channelID != m.currentChannelID() {
		return m, nil
	}
	oldOffset := m.viewport.YOffset
	oldTotal := m.viewport.TotalLineCount()
	seen := map[string]bool{}
	for _, existing := range m.messages {
		seen[existing.ID] = true
	}
	var fresh []*discordgo.Message
	for _, msg2 := range msg.messages {
		if msg2 != nil && !seen[msg2.ID] {
			seen[msg2.ID] = true
			fresh = append(fresh, msg2)
		}
	}
	if len(fresh) == 0 {
		m.hasMore = false
		return m, nil
	}
	m.messages = append(fresh, m.messages...)
	m.hasMore = len(msg.messages) >= 50
	m.oldestID = m.messages[0].ID
	m.refreshViewport()
	added := m.viewport.TotalLineCount() - oldTotal
	m.viewport.SetYOffset(oldOffset + added)
	return m, nil
}

func (m *Model) currentChannelID() string {
	if ch := m.channel(); ch != nil {
		return ch.ID
	}
	return ""
}

func (m *Model) onMessageCreate(msg *discordgo.Message) {
	if msg == nil {
		return
	}
	ch, _ := m.resolver.ChannelByID(msg.ChannelID)
	if ch != nil {
		ch.LastMessageID = msg.ID
	}
	isCurrent := msg.ChannelID == m.currentChannelID()
	if isCurrent && m.mode == ModeChannels {
		atBottom := m.viewport.AtBottom()
		m.addMessage(msg)
		m.refreshViewport()
		if atBottom {
			m.viewport.GotoBottom()
		}
	}
	if m.isMention(msg) {
		rs := m.readStates[msg.ChannelID]
		rs.ChannelID = msg.ChannelID
		rs.MentionCount++
		m.readStates[msg.ChannelID] = rs
		if !m.hasMention(msg.ID) {
			items := m.enrichMentions([]*discordgo.Message{msg})
			if len(items) > 0 {
				items[0].Unread = true
				m.mentions = append(items, m.mentions...)
			}
		}
	}
	m.computeReadCounts()
}

func (m *Model) isMention(msg *discordgo.Message) bool {
	if msg == nil || m.me == nil || msg.Author == nil || msg.Author.ID == m.me.ID {
		return false
	}
	if msg.GuildID == "" {
		return true
	}
	for _, u := range msg.Mentions {
		if u != nil && u.ID == m.me.ID {
			return true
		}
	}
	if msg.MentionEveryone {
		return true
	}
	if msg.ReferencedMessage != nil && msg.ReferencedMessage.Author != nil && msg.ReferencedMessage.Author.ID == m.me.ID {
		return true
	}
	return false
}

func (m *Model) hasMention(id string) bool {
	for _, item := range m.mentions {
		if item.Message != nil && item.Message.ID == id {
			return true
		}
	}
	return false
}

func (m *Model) onMessageUpdate(msg *discordgo.Message) {
	if msg == nil {
		return
	}
	for i, existing := range m.messages {
		if existing.ID == msg.ID {
			m.messages[i] = msg
			break
		}
	}
	for i, item := range m.mentions {
		if item.Message != nil && item.Message.ID == msg.ID {
			m.mentions[i].Message = msg
			m.updateMentionUnread(&m.mentions[i])
			break
		}
	}
	if msg.ChannelID == m.currentChannelID() {
		m.refreshViewport()
	}
}

func (m *Model) onMessageDelete(id, channelID string) {
	m.removeMessage(id)
	if channelID == m.currentChannelID() {
		m.refreshViewport()
	}
	m.computeReadCounts()
}

func (m *Model) scrollToMessage(id string) {
	off, ok := m.messageOffsets[id]
	if !ok {
		return
	}
	m.viewport.SetYOffset(off - m.viewport.Height/2)
}
