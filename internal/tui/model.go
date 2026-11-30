package tui

import (
	"context"
	"sort"
	"strings"
	"time"

	"dcord/internal/discord"
	"github.com/bwmarrin/discordgo"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

// Mode is the main view.
type Mode int

const (
	ModeChannels Mode = iota
	ModeMentions
)

// Focus is the active pane.
type Focus int

const (
	FocusGuilds Focus = iota
	FocusChannels
	FocusMessages
	FocusMentions
)

type guildKind int

const (
	guildMentions guildKind = iota
	guildDMs
	guildReal
)

type guildItem struct {
	Kind     guildKind
	ID       string
	Name     string
	Guild    *discordgo.Guild
	Mentions int
	Unread   bool
}

type channelItem struct {
	ID       string
	Name     string
	Category string
	Type     discordgo.ChannelType
	Channel  *discordgo.Channel
	GuildID  string
	Mentions int
	Unread   bool
}

type mentionItem struct {
	Message     *discordgo.Message
	ChannelID   string
	GuildID     string
	ChannelName string
	GuildName   string
	Unread      bool
}

// Model is the Bubble Tea model.
type Model struct {
	client   *discord.Client
	resolver *discord.Resolver
	events   <-chan tea.Msg
	me       *discordgo.User

	width  int
	height int

	mode  Mode
	focus Focus

	guilds   []guildItem
	channels []channelItem
	messages []*discordgo.Message
	mentions []mentionItem

	guildIdx   int
	channelIdx int
	mentionIdx int

	viewport        viewport.Model
	composer        textarea.Model
	composing       bool
	showHelp        bool
	loadingMsgs     bool
	loadingOlder    bool
	loadingMentions bool

	hasMore     bool
	oldestID    string
	highlightID string

	readStates    map[string]discord.ReadState
	totalMentions int

	status    string
	statusErr bool
	connected bool

	requestSeq int

	messageOffsets map[string]int

	guildW   int
	channelW int
	msgW     int
	mainH    int
}

// New builds the initial model from a connected client.
func New(c *discord.Client, events <-chan tea.Msg) *Model {
	ready := c.Ready()
	m := &Model{
		client:         c,
		resolver:       discord.NewResolver(ready),
		events:         events,
		me:             c.Me(),
		readStates:     c.ReadStates(),
		connected:      true,
		messageOffsets: map[string]int{},
	}
	if m.readStates == nil {
		m.readStates = map[string]discord.ReadState{}
	}
	if m.me != nil {
		m.status = "connected as " + displayUser(m.me)
	} else {
		m.status = "connected"
	}

	m.guilds = []guildItem{
		{Kind: guildMentions, Name: "Mentions"},
		{Kind: guildDMs, Name: "Direct Messages"},
	}
	if ready != nil {
		gs := append([]*discordgo.Guild(nil), ready.Guilds...)
		sort.SliceStable(gs, func(i, j int) bool {
			return strings.ToLower(gs[i].Name) < strings.ToLower(gs[j].Name)
		})
		for _, g := range gs {
			if g == nil {
				continue
			}
			m.guilds = append(m.guilds, guildItem{
				Kind:  guildReal,
				ID:    g.ID,
				Name:  discord.GuildDisplayName(g),
				Guild: g,
			})
		}
	}

	m.computeReadCounts()
	m.mode = ModeChannels
	m.focus = FocusChannels
	m.guildIdx = m.firstGuildIndex()
	if m.totalMentions > 0 {
		m.mode = ModeMentions
		m.focus = FocusMentions
		m.guildIdx = 0
	}
	m.buildChannels()
	if m.mode == ModeChannels {
		m.pickInitialChannel()
	}

	m.viewport = viewport.New(78, 20)
	m.viewport.MouseWheelEnabled = true

	ta := textarea.New()
	ta.Placeholder = "Message"
	ta.CharLimit = 2000
	ta.ShowLineNumbers = false
	ta.Prompt = "> "
	ta.SetWidth(78)
	ta.SetHeight(1)
	ta.KeyMap.InsertNewline.SetKeys("ctrl+j")
	ta.Blur()
	m.composer = ta
	m.updateComposerPlaceholder()

	m.refreshViewport()
	return m
}

// Init starts the initial fetches and event pump.
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{waitForEvent(m.events)}
	if m.mode == ModeMentions {
		cmds = append(cmds, m.loadMentions())
	}
	if ch := m.channel(); ch != nil {
		cmds = append(cmds, m.loadMessages(ch.ID, ""))
	}
	return tea.Batch(cmds...)
}

func (m *Model) firstGuildIndex() int {
	if len(m.guilds) > 2 {
		return 2
	}
	if len(m.guilds) > 1 {
		return 1
	}
	return 0
}

func (m *Model) guild() *guildItem {
	if m.guildIdx >= 0 && m.guildIdx < len(m.guilds) {
		return &m.guilds[m.guildIdx]
	}
	return nil
}

func (m *Model) channel() *channelItem {
	if m.channelIdx >= 0 && m.channelIdx < len(m.channels) {
		return &m.channels[m.channelIdx]
	}
	return nil
}

func (m *Model) buildChannels() {
	prevID := ""
	if ch := m.channel(); ch != nil {
		prevID = ch.ID
	}
	m.channels = nil
	g := m.guild()
	if g != nil {
		switch g.Kind {
		case guildDMs:
			for _, ch := range m.resolver.DMChannels() {
				m.channels = append(m.channels, m.makeChannelItem(ch, ""))
			}
		case guildReal:
			for _, ch := range m.resolver.GuildChannels(g.Guild) {
				category := m.resolver.CategoryName(g.Guild, ch)
				m.channels = append(m.channels, m.makeChannelItem(ch, category))
			}
		}
	}
	m.channelIdx = 0
	for i := range m.channels {
		if m.channels[i].ID == prevID {
			m.channelIdx = i
			break
		}
	}
	m.updateComposerPlaceholder()
}

func (m *Model) makeChannelItem(ch *discordgo.Channel, category string) channelItem {
	name := ch.Name
	if ch.Type == discordgo.ChannelTypeDM || ch.Type == discordgo.ChannelTypeGroupDM {
		name = m.resolver.DMName(ch)
	}
	item := channelItem{
		ID:       ch.ID,
		Name:     name,
		Category: category,
		Type:     ch.Type,
		Channel:  ch,
		GuildID:  ch.GuildID,
	}
	if rs, ok := m.readStates[ch.ID]; ok {
		item.Mentions = rs.MentionCount
		if ch.LastMessageID != "" && rs.LastMessageID != ch.LastMessageID {
			item.Unread = true
		}
	}
	return item
}

func (m *Model) pickInitialChannel() {
	if len(m.channels) == 0 {
		return
	}
	// Prefer a channel with mentions, then any unread channel.
	for i := range m.channels {
		if m.channels[i].Mentions > 0 {
			m.channelIdx = i
			return
		}
	}
	for i := range m.channels {
		if m.channels[i].Unread {
			m.channelIdx = i
			return
		}
	}
	m.channelIdx = 0
}

func (m *Model) computeReadCounts() {
	total := 0
	for i := range m.guilds {
		g := &m.guilds[i]
		g.Mentions = 0
		g.Unread = false
		switch g.Kind {
		case guildMentions:
			// Filled in after the loop.
		case guildDMs:
			for _, ch := range m.resolver.DMs {
				if rs, ok := m.readStates[ch.ID]; ok {
					g.Mentions += rs.MentionCount
					if rs.MentionCount > 0 || (ch.LastMessageID != "" && rs.LastMessageID != ch.LastMessageID) {
						g.Unread = true
					}
					total += rs.MentionCount
				}
			}
		case guildReal:
			for _, ch := range g.Guild.Channels {
				if !discord.Readable(ch) {
					continue
				}
				if rs, ok := m.readStates[ch.ID]; ok {
					g.Mentions += rs.MentionCount
					if rs.MentionCount > 0 || (ch.LastMessageID != "" && rs.LastMessageID != ch.LastMessageID) {
						g.Unread = true
					}
					total += rs.MentionCount
				}
			}
		}
	}
	m.totalMentions = total
	if len(m.guilds) > 0 {
		m.guilds[0].Mentions = total
		m.guilds[0].Unread = total > 0
	}
	for i := range m.channels {
		if rs, ok := m.readStates[m.channels[i].ID]; ok {
			m.channels[i].Mentions = rs.MentionCount
			m.channels[i].Unread = m.channels[i].Channel.LastMessageID != "" && rs.LastMessageID != m.channels[i].Channel.LastMessageID
		}
	}
	for i := range m.mentions {
		m.updateMentionUnread(&m.mentions[i])
	}
}

func (m *Model) updateMentionUnread(item *mentionItem) {
	rs, ok := m.readStates[item.ChannelID]
	if !ok {
		return
	}
	item.Unread = discord.SnowflakeAfter(item.Message.ID, rs.LastMessageID)
}

func (m *Model) updateComposerPlaceholder() {
	ch := m.channel()
	if ch == nil {
		m.composer.Placeholder = "Message"
		return
	}
	if ch.Type == discordgo.ChannelTypeDM || ch.Type == discordgo.ChannelTypeGroupDM {
		m.composer.Placeholder = "Message " + ch.Name
	} else {
		m.composer.Placeholder = "Message #" + ch.Name
	}
}

func (m *Model) layout() {
	if m.width <= 0 || m.height <= 0 {
		return
	}
	bottom := 4
	m.mainH = m.height - bottom
	if m.mainH < 5 {
		m.mainH = 5
	}
	m.guildW = 0
	m.channelW = 0
	switch {
	case m.width >= 110:
		m.guildW, m.channelW = 22, 26
	case m.width >= 90:
		m.guildW, m.channelW = 20, 24
	case m.width >= 72:
		m.guildW, m.channelW = 18, 20
	default:
		m.channelW = m.width / 3
		if m.channelW < 14 {
			m.channelW = 14
		}
		if m.channelW > 22 {
			m.channelW = 22
		}
	}
	if m.mode == ModeMentions {
		m.channelW = 0
	}
	if m.guildW > 0 && m.width-m.guildW-m.channelW < 24 {
		m.guildW = 0
	}
	m.msgW = m.width - m.guildW - m.channelW
	if m.msgW < 16 {
		m.msgW = 16
	}
	m.viewport.Width = m.msgW - 2
	m.viewport.Height = m.mainH - 3
	if m.viewport.Width < 10 {
		m.viewport.Width = 10
	}
	if m.viewport.Height < 1 {
		m.viewport.Height = 1
	}
	m.composer.SetWidth(m.width - 2)
	m.composer.SetHeight(1)
	m.refreshViewport()
}

func (m *Model) loadMessages(channelID, aroundID string) tea.Cmd {
	m.requestSeq++
	seq := m.requestSeq
	m.loadingMsgs = true
	m.loadingOlder = false
	m.messages = nil
	m.highlightID = aroundID
	m.hasMore = false
	m.oldestID = ""
	m.viewport.GotoBottom()
	m.refreshViewport()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		msgs, err := m.client.Messages(ctx, channelID, 50, "", "", aroundID)
		if err == nil {
			reverseMessages(msgs)
		}
		return messagesLoadedMsg{seq: seq, channelID: channelID, messages: msgs, aroundID: aroundID, err: err}
	}
}

func (m *Model) loadOlder() tea.Cmd {
	if m.loadingOlder || m.loadingMsgs || !m.hasMore || m.oldestID == "" {
		return nil
	}
	ch := m.channel()
	if ch == nil {
		return nil
	}
	m.loadingOlder = true
	m.requestSeq++
	seq := m.requestSeq
	channelID := ch.ID
	before := m.oldestID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		msgs, err := m.client.Messages(ctx, channelID, 50, before, "", "")
		if err == nil {
			reverseMessages(msgs)
		}
		return olderMessagesLoadedMsg{seq: seq, channelID: channelID, beforeID: before, messages: msgs, err: err}
	}
}

func (m *Model) loadMentions() tea.Cmd {
	m.loadingMentions = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		msgs, err := m.client.UserMentions(ctx, 50)
		return mentionsLoadedMsg{messages: msgs, err: err}
	}
}

func (m *Model) enrichMentions(msgs []*discordgo.Message) []mentionItem {
	seen := map[string]bool{}
	out := make([]mentionItem, 0, len(msgs))
	for _, msg := range msgs {
		if msg == nil || seen[msg.ID] {
			continue
		}
		seen[msg.ID] = true
		ch, g := m.resolver.ChannelByID(msg.ChannelID)
		item := mentionItem{
			Message:     msg,
			ChannelID:   msg.ChannelID,
			GuildID:     msg.GuildID,
			ChannelName: "unknown channel",
			GuildName:   "Direct Messages",
		}
		if ch != nil {
			item.ChannelName = m.resolver.ChannelName(ch)
			item.GuildName = m.resolver.GuildName(ch)
			if g != nil {
				item.GuildName = g.Name
			}
		}
		m.updateMentionUnread(&item)
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return discord.SnowflakeAfter(out[i].Message.ID, out[j].Message.ID)
	})
	return out
}

func (m *Model) openMentions(fromGuild bool) tea.Cmd {
	if fromGuild {
		m.guildIdx = 0
	}
	m.mode = ModeMentions
	m.focus = FocusMentions
	m.channelW = 0
	m.layout()
	return m.loadMentions()
}

func (m *Model) closeMentions() tea.Cmd {
	m.mode = ModeChannels
	m.focus = FocusChannels
	if m.guildIdx == 0 {
		m.guildIdx = m.firstGuildIndex()
	}
	m.buildChannels()
	if ch := m.channel(); ch != nil {
		m.focus = FocusChannels
		m.layout()
		return m.loadMessages(ch.ID, "")
	}
	m.focus = FocusGuilds
	m.layout()
	return nil
}

func (m *Model) jumpToMention(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.mentions) {
		return nil
	}
	item := m.mentions[idx]
	ch, g := m.resolver.ChannelByID(item.ChannelID)
	if ch == nil {
		m.setStatus("channel for this mention is not in the current session", true)
		return nil
	}
	if g != nil {
		if gi := m.guildIndexByID(g.ID); gi >= 0 {
			m.guildIdx = gi
		}
	} else {
		m.guildIdx = 1
	}
	m.buildChannels()
	found := -1
	for i := range m.channels {
		if m.channels[i].ID == ch.ID {
			found = i
			break
		}
	}
	if found < 0 {
		m.setStatus("this mention is in a channel dcord cannot open (thread or forum)", true)
		return nil
	}
	m.channelIdx = found
	m.mode = ModeChannels
	m.focus = FocusMessages
	m.layout()
	return m.loadMessages(ch.ID, item.Message.ID)
}

func (m *Model) guildIndexByID(id string) int {
	for i := range m.guilds {
		if m.guilds[i].Kind == guildReal && m.guilds[i].ID == id {
			return i
		}
	}
	return -1
}

func (m *Model) setStatus(s string, isErr bool) {
	m.status = s
	m.statusErr = isErr
}

func reverseMessages(msgs []*discordgo.Message) {
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
}

func (m *Model) addMessage(msg *discordgo.Message) {
	if msg == nil || msg.ID == "" {
		return
	}
	for _, existing := range m.messages {
		if existing.ID == msg.ID {
			return
		}
	}
	m.messages = append(m.messages, msg)
	sort.SliceStable(m.messages, func(i, j int) bool {
		return discord.SnowflakeAfter(m.messages[j].ID, m.messages[i].ID)
	})
}

func (m *Model) removeMessage(id string) {
	out := m.messages[:0]
	for _, msg := range m.messages {
		if msg.ID != id {
			out = append(out, msg)
		}
	}
	m.messages = out
	outM := m.mentions[:0]
	for _, item := range m.mentions {
		if item.Message.ID != id {
			outM = append(outM, item)
		}
	}
	m.mentions = outM
}
