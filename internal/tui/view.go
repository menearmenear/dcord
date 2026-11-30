package tui

import (
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/charmbracelet/lipgloss"
)

type paneRow struct {
	text     string
	selected bool
	header   bool
}

// View renders the whole UI.
func (m *Model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return "loading dcord..."
	}
	if m.showHelp {
		return m.renderHelp()
	}
	if m.mainH <= 0 {
		m.layout()
	}
	mainH := m.mainH
	var panes []string
	if m.mode == ModeMentions {
		if m.guildW > 0 {
			panes = append(panes, m.paneView(m.renderGuilds(m.guildW-2, mainH-2), m.guildW, mainH, m.focus == FocusGuilds))
		}
		mentionW := m.width
		if m.guildW > 0 {
			mentionW = m.width - m.guildW
		}
		panes = append(panes, m.paneView(m.renderMentions(mentionW-2, mainH-2), mentionW, mainH, m.focus == FocusMentions))
	} else {
		if m.guildW > 0 {
			panes = append(panes, m.paneView(m.renderGuilds(m.guildW-2, mainH-2), m.guildW, mainH, m.focus == FocusGuilds))
		}
		if m.channelW > 0 {
			panes = append(panes, m.paneView(m.renderChannels(m.channelW-2, mainH-2), m.channelW, mainH, m.focus == FocusChannels))
		}
		msgW := m.msgW
		panes = append(panes, m.paneView(m.renderMessagesPane(msgW-2, mainH-2), msgW, mainH, m.focus == FocusMessages))
	}
	main := lipgloss.JoinHorizontal(lipgloss.Top, panes...)
	composer := m.renderComposer(m.width)
	status := m.renderStatus(m.width)
	return lipgloss.JoinVertical(lipgloss.Left, main, composer, status)
}

func (m *Model) paneView(content string, width, height int, focused bool) string {
	innerW, innerH := width-2, height-2
	if innerW < 1 || innerH < 1 {
		return ""
	}
	lines := strings.Split(content, "\n")
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	for i := range lines {
		lines[i] = lipglossMaxWidth(lines[i], innerW)
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	content = strings.Join(lines, "\n")
	return borderStyle(focused).
		Width(innerW).
		Height(innerH).
		Render(content)
}

func (m *Model) renderGuilds(width, height int) string {
	if width < 1 {
		return ""
	}
	rows := make([]paneRow, 0, len(m.guilds)+4)
	mentionsText := "@ Mentions"
	if m.guilds[0].Mentions > 0 {
		mentionsText += fmt.Sprintf(" (%d)", m.guilds[0].Mentions)
	}
	rows = append(rows, paneRow{text: mentionsText, selected: m.guildIdx == 0})
	dmsText := "Direct Messages"
	if m.guilds[1].Mentions > 0 {
		dmsText += fmt.Sprintf(" (%d)", m.guilds[1].Mentions)
	}
	if m.guilds[1].Unread && m.guilds[1].Mentions == 0 {
		dmsText += " •"
	}
	rows = append(rows, paneRow{text: dmsText, selected: m.guildIdx == 1})
	rows = append(rows, paneRow{text: strings.Repeat("─", width), header: true})
	rows = append(rows, paneRow{text: "SERVERS", header: true})
	for i := 2; i < len(m.guilds); i++ {
		g := m.guilds[i]
		text := g.Name
		if g.Mentions > 0 {
			text += fmt.Sprintf(" (%d)", g.Mentions)
		} else if g.Unread {
			text += " •"
		}
		rows = append(rows, paneRow{text: text, selected: m.guildIdx == i})
	}
	return renderPaneRows(rows, width, height)
}

func (m *Model) renderChannels(width, height int) string {
	if width < 1 {
		return ""
	}
	g := m.guild()
	title := "Channels"
	if g != nil {
		title = g.Name
		if g.Kind == guildDMs {
			title = "Direct Messages"
		}
	}
	rows := []paneRow{{text: title, header: true}}
	prevCat := ""
	for i, ch := range m.channels {
		if ch.Category != "" && ch.Category != prevCat {
			rows = append(rows, paneRow{text: strings.ToUpper(ch.Category), header: true})
		}
		prevCat = ch.Category
		prefix := "#"
		if ch.Type == discordgo.ChannelTypeDM || ch.Type == discordgo.ChannelTypeGroupDM {
			prefix = "@"
		}
		text := prefix + " " + ch.Name
		if ch.Mentions > 0 {
			text += fmt.Sprintf(" (%d)", ch.Mentions)
		} else if ch.Unread {
			text += " •"
		}
		rows = append(rows, paneRow{text: text, selected: i == m.channelIdx})
	}
	if len(m.channels) == 0 {
		rows = append(rows, paneRow{text: "No text channels", header: true})
	}
	return renderPaneRows(rows, width, height)
}

func (m *Model) renderMessagesPane(width, height int) string {
	if width < 1 || height < 1 {
		return ""
	}
	ch := m.channel()
	title := "Messages"
	if ch != nil {
		title = m.resolver.ChannelName(ch.Channel)
		guildName := m.resolver.GuildName(ch.Channel)
		if guildName != "" {
			title += "  ·  " + guildName
		}
	}
	header := styleChannel.Bold(true).Render(lipglossMaxWidth(title, width))
	m.viewport.Width = width
	m.viewport.Height = max(1, height-1)
	body := m.viewport.View()
	return header + "\n" + body
}

func (m *Model) renderMentions(width, height int) string {
	if width < 1 || height < 1 {
		return ""
	}
	header := styleChannel.Bold(true).Render("@ Mentions")
	if m.guilds[0].Mentions > 0 {
		header += styleMuted.Render(fmt.Sprintf("  %d unread", m.guilds[0].Mentions))
	}
	if m.loadingMentions {
		header += styleDim.Render("  · loading...")
	}
	if len(m.mentions) == 0 {
		body := styleMuted.Render("No recent mentions.")
		if m.loadingMentions {
			body = styleMuted.Render("Loading mentions...")
		} else {
			body += "\n\n" + styleDim.Render("Press esc to go back to channels.")
		}
		return header + "\n" + body
	}
	perPage := max(1, (height-1)/4)
	start := m.mentionIdx - perPage/2
	if start < 0 {
		start = 0
	}
	if start+perPage > len(m.mentions) {
		start = len(m.mentions) - perPage
	}
	if start < 0 {
		start = 0
	}
	var lines []string
	for i := start; i < len(m.mentions) && i < start+perPage; i++ {
		lines = append(lines, m.renderMentionItem(m.mentions[i], width, i == m.mentionIdx)...)
		lines = append(lines, "")
	}
	return header + "\n" + strings.Join(lines, "\n")
}

func (m *Model) renderMentionItem(item mentionItem, width int, selected bool) []string {
	msg := item.Message
	if msg == nil {
		return nil
	}
	dot := ""
	if item.Unread {
		dot = "• "
	}
	left := dot + item.ChannelName
	right := displayUser(msg.Author) + " · " + formatTime(messageTime(msg))
	header := styleChannel.Render(left) + styleMuted.Render("  ·  "+item.GuildName)
	rightW := lipgloss.Width(right)
	leftW := lipgloss.Width(header)
	gap := width - leftW - rightW
	if gap < 1 {
		header = lipglossMaxWidth(header, max(1, width-rightW-1))
		gap = max(1, width-lipgloss.Width(header)-rightW)
	}
	header = header + strings.Repeat(" ", gap) + styleMuted.Render(right)
	header = lipglossMaxWidth(header, width)

	plain := strings.ReplaceAll(m.cleanContent(msg), "\n", " ")
	contentLines := wrapText(plain, max(1, width-2))
	if len(contentLines) > 2 {
		contentLines = append(contentLines[:2], "…")
	}
	lines := []string{header}
	for _, line := range contentLines {
		lines = append(lines, "  "+styleText.Render(line))
	}
	if selected {
		for i, line := range lines {
			lines[i] = styleSelected.Width(width).Render(stripANSI(line))
		}
	}
	return lines
}

func renderPaneRows(rows []paneRow, width, height int) string {
	if height <= 0 || len(rows) == 0 {
		return ""
	}
	visible := windowRows(rows, height)
	var out []string
	for _, row := range visible {
		text := truncatePlain(row.text, width)
		switch {
		case row.selected:
			out = append(out, styleSelected.Width(width).Render(text))
		case row.header:
			out = append(out, styleDim.Width(width).Render(text))
		default:
			out = append(out, styleText.Width(width).Render(text))
		}
	}
	return strings.Join(out, "\n")
}

func windowRows(rows []paneRow, height int) []paneRow {
	if height <= 0 || len(rows) <= height {
		return rows
	}
	sel := 0
	for i, r := range rows {
		if r.selected {
			sel = i
			break
		}
	}
	start := sel - height/2
	if start < 0 {
		start = 0
	}
	if start+height > len(rows) {
		start = len(rows) - height
	}
	return rows[start : start+height]
}

func (m *Model) renderComposer(width int) string {
	if width < 4 {
		return ""
	}
	innerW := width - 2
	var content string
	if m.composing {
		content = m.composer.View()
		content = strings.TrimRight(content, "\n")
		if content == "" {
			content = "> "
		}
	} else {
		placeholder := m.composer.Placeholder
		if placeholder == "" {
			placeholder = "Message"
		}
		content = styleMuted.Render("> " + placeholder)
	}
	content = lipglossMaxWidth(content, innerW)
	return borderStyle(m.composing).
		Width(innerW).
		Height(1).
		Render(content)
}

func (m *Model) renderStatus(width int) string {
	if width < 1 {
		return ""
	}
	left := styleOK.Render("● ") + styleMuted.Render(m.status)
	if !m.connected {
		left = styleError.Render("○ " + m.status)
	} else if m.statusErr {
		left = styleError.Render("● " + m.status)
	}
	if m.status == "" {
		left = styleOK.Render("● connected")
	}
	hints := "tab focus · j/k move · enter open · i type · m mentions · ? help · q quit"
	if width < 110 {
		hints = "tab · j/k · enter · i · m · ? · q"
	}
	left = lipglossMaxWidth(left, max(1, width-2))
	gap := width - lipgloss.Width(left) - lipgloss.Width(hints)
	if gap < 1 {
		hints = truncatePlain(hints, max(0, width-lipgloss.Width(left)-1))
		gap = max(1, width-lipgloss.Width(left)-lipgloss.Width(hints))
	}
	return left + strings.Repeat(" ", gap) + styleDim.Render(hints)
}

func (m *Model) renderHelp() string {
	rows := [][2]string{
		{"tab", "switch panes"},
		{"j / k", "move or scroll"},
		{"enter", "open channel / jump to mention"},
		{"i", "write a message"},
		{"esc", "cancel / leave mentions"},
		{"m", "mentions inbox"},
		{"a", "mark channel read"},
		{"r", "refresh"},
		{"g / G", "top / bottom"},
		{"ctrl+j", "newline in composer"},
		{"?", "close this help"},
		{"q", "quit"},
	}
	var b strings.Builder
	b.WriteString(styleBold.Foreground(colorBlurple).Render("dcord"))
	b.WriteString(styleMuted.Render("  terminal Discord"))
	b.WriteString("\n\n")
	for _, r := range rows {
		b.WriteString(styleChannel.Width(10).Render(r[0]))
		b.WriteString(styleText.Render(r[1]))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(styleDim.Render("press ? or esc to close"))
	boxW := min(56, max(20, m.width-4))
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBlurple).
		Padding(1, 2).
		Width(boxW).
		Render(b.String())
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}
