package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

var (
	userMentionRe    = regexp.MustCompile(`<@!?(\d+)>`)
	channelMentionRe = regexp.MustCompile(`<#(\d+)>`)
	roleMentionRe    = regexp.MustCompile(`<@&(\d+)>`)
	emojiRe          = regexp.MustCompile(`<(a?):([A-Za-z0-9_~]+):(\d+)>`)
	timeRe           = regexp.MustCompile(`<t:(\d+)(?::([tTdDfFR]))?>`)
	codeRe           = regexp.MustCompile("`([^`\\n]+)`")
	boldRe           = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	italicRe         = regexp.MustCompile(`\*([^*\n]+)\*`)
	strikeRe         = regexp.MustCompile(`~~([^~\n]+)~~`)
	underlineRe      = regexp.MustCompile(`__([^_\n]+)__`)
	linkRe           = regexp.MustCompile(`https?://[^\s<>]+`)
	textMentionRe    = regexp.MustCompile(`@[A-Za-z0-9_.-]+`)
	textChannelRe    = regexp.MustCompile(`#[A-Za-z0-9_-]+`)
	ansiRe           = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
)

func displayUser(u *discordgo.User) string {
	if u == nil {
		return "unknown"
	}
	if u.GlobalName != "" {
		return u.GlobalName
	}
	if u.Discriminator != "" && u.Discriminator != "0" {
		return u.Username + "#" + u.Discriminator
	}
	return u.Username
}

func authorID(u *discordgo.User) string {
	if u == nil {
		return ""
	}
	return u.ID
}

func messageTime(msg *discordgo.Message) time.Time {
	if msg == nil {
		return time.Time{}
	}
	if !msg.Timestamp.IsZero() {
		return msg.Timestamp
	}
	if t, err := discordgo.SnowflakeTimestamp(msg.ID); err == nil {
		return t
	}
	return time.Time{}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	lt := t.Local()
	now := time.Now()
	if lt.Year() == now.Year() && lt.YearDay() == now.YearDay() {
		return lt.Format("15:04")
	}
	if lt.Year() == now.Year() {
		return lt.Format("Jan 2 15:04")
	}
	return lt.Format("2006-01-02 15:04")
}

func sameGroup(prev, cur *discordgo.Message) bool {
	if prev == nil || cur == nil || prev.Author == nil || cur.Author == nil {
		return false
	}
	if prev.Author.ID != cur.Author.ID {
		return false
	}
	if prev.Type != discordgo.MessageTypeDefault || cur.Type != discordgo.MessageTypeDefault {
		return false
	}
	if cur.ReferencedMessage != nil {
		return false
	}
	pt, ct := messageTime(prev), messageTime(cur)
	if pt.IsZero() || ct.IsZero() {
		return false
	}
	return ct.Sub(pt) < 7*time.Minute
}

func stripANSI(s string) string {
	return ansiRe.ReplaceAllString(s, "")
}

func humanSize(n int) string {
	if n <= 0 {
		return "0 B"
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := int64(n) / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func truncatePlain(s string, width int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if width <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if w+rw > width-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + "…"
}

// wrapText wraps plain text to width, preserving paragraph breaks and
// splitting words that are longer than the line.
func wrapText(s string, width int) []string {
	if width < 1 {
		width = 1
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	var out []string
	for _, para := range strings.Split(s, "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		var line string
		flush := func() {
			if line != "" {
				out = append(out, line)
				line = ""
			}
		}
		for _, word := range strings.Fields(para) {
			ww := runewidth.StringWidth(word)
			if line == "" {
				if ww <= width {
					line = word
					continue
				}
				chunks := splitWord(word, width)
				for i, c := range chunks {
					if i == len(chunks)-1 {
						line = c
					} else {
						out = append(out, c)
					}
				}
				continue
			}
			if runewidth.StringWidth(line)+1+ww <= width {
				line += " " + word
				continue
			}
			flush()
			if ww <= width {
				line = word
				continue
			}
			chunks := splitWord(word, width)
			for i, c := range chunks {
				if i == len(chunks)-1 {
					line = c
				} else {
					out = append(out, c)
				}
			}
		}
		flush()
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

func splitWord(word string, width int) []string {
	if width < 1 {
		width = 1
	}
	var out []string
	var b strings.Builder
	w := 0
	for _, r := range word {
		rw := runewidth.RuneWidth(r)
		if w+rw > width && b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
			w = 0
		}
		b.WriteRune(r)
		w += rw
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

func (m *Model) roleName(guildID, roleID string) string {
	g := m.resolver.GuildByID(guildID)
	if g == nil {
		return ""
	}
	for _, r := range g.Roles {
		if r.ID == roleID {
			return r.Name
		}
	}
	return ""
}

func (m *Model) cleanContent(msg *discordgo.Message) string {
	if msg == nil {
		return ""
	}
	s := msg.Content

	// Known mentions carry user objects, so they can be replaced with a
	// readable name before the generic regex handles leftovers.
	for _, u := range msg.Mentions {
		if u == nil {
			continue
		}
		name := displayUser(u)
		if m.me != nil && u.ID == m.me.ID {
			name = "you"
		}
		s = strings.ReplaceAll(s, "<@"+u.ID+">", "@"+name)
		s = strings.ReplaceAll(s, "<@!"+u.ID+">", "@"+name)
	}
	s = userMentionRe.ReplaceAllStringFunc(s, func(tok string) string {
		sub := userMentionRe.FindStringSubmatch(tok)
		if len(sub) == 2 && m.me != nil && sub[1] == m.me.ID {
			return "@you"
		}
		return "@user"
	})
	s = channelMentionRe.ReplaceAllStringFunc(s, func(tok string) string {
		sub := channelMentionRe.FindStringSubmatch(tok)
		if len(sub) == 2 {
			if ch, _ := m.resolver.ChannelByID(sub[1]); ch != nil {
				return "#" + ch.Name
			}
		}
		return "#channel"
	})
	s = roleMentionRe.ReplaceAllStringFunc(s, func(tok string) string {
		sub := roleMentionRe.FindStringSubmatch(tok)
		if len(sub) == 2 {
			if name := m.roleName(msg.GuildID, sub[1]); name != "" {
				return "@" + name
			}
		}
		return "@role"
	})
	s = emojiRe.ReplaceAllString(s, ":$2:")
	s = timeRe.ReplaceAllStringFunc(s, func(tok string) string {
		sub := timeRe.FindStringSubmatch(tok)
		if len(sub) < 2 {
			return tok
		}
		unix, err := strconv.ParseInt(sub[1], 10, 64)
		if err != nil {
			return tok
		}
		t := time.Unix(unix, 0)
		style := ""
		if len(sub) > 2 {
			style = sub[2]
		}
		switch style {
		case "t":
			return t.Local().Format("15:04")
		case "T":
			return t.Local().Format("15:04:05")
		case "d":
			return t.Local().Format("2006-01-02")
		case "D":
			return t.Local().Format("January 2, 2006")
		case "f":
			return t.Local().Format("January 2, 2006 15:04")
		case "F":
			return t.Local().Format("Monday, January 2, 2006 15:04")
		case "R":
			return relativeTime(t)
		default:
			return t.Local().Format("Jan 2, 2006 15:04")
		}
	})
	s = strings.NewReplacer(
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", `"`,
		"&#39;", "'",
	).Replace(s)
	return strings.TrimRight(s, "\n")
}

func relativeTime(t time.Time) string {
	d := time.Since(t)
	future := d < 0
	if future {
		d = -d
	}
	var v string
	switch {
	case d < time.Minute:
		v = "a few seconds"
	case d < time.Hour:
		v = fmt.Sprintf("%d minutes", int(d.Minutes()))
	case d < 24*time.Hour:
		v = fmt.Sprintf("%d hours", int(d.Hours()))
	case d < 30*24*time.Hour:
		v = fmt.Sprintf("%d days", int(d.Hours()/24))
	case d < 365*24*time.Hour:
		v = fmt.Sprintf("%d months", int(d.Hours()/(24*30)))
	default:
		v = fmt.Sprintf("%d years", int(d.Hours()/(24*365)))
	}
	if future {
		return "in " + v
	}
	return v + " ago"
}

// styleInline applies a small subset of Discord markdown to one wrapped line.
func styleInline(s string) string {
	type codeSpan struct{ text string }
	var codes []codeSpan
	s = codeRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := codeRe.FindStringSubmatch(m)
		text := m
		if len(sub) == 2 {
			text = sub[1]
		}
		codes = append(codes, codeSpan{text: text})
		return fmt.Sprintf("\x00C%d\x00", len(codes)-1)
	})

	s = boldRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := boldRe.FindStringSubmatch(m)
		if len(sub) == 2 {
			return styleBold.Render(sub[1])
		}
		return m
	})
	s = italicRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := italicRe.FindStringSubmatch(m)
		if len(sub) == 2 {
			return styleItalic.Render(sub[1])
		}
		return m
	})
	s = strikeRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := strikeRe.FindStringSubmatch(m)
		if len(sub) == 2 {
			return styleStrike.Render(sub[1])
		}
		return m
	})
	s = underlineRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := underlineRe.FindStringSubmatch(m)
		if len(sub) == 2 {
			return styleUnder.Render(sub[1])
		}
		return m
	})
	s = textMentionRe.ReplaceAllStringFunc(s, func(m string) string {
		return styleMention.Render(m)
	})
	s = textChannelRe.ReplaceAllStringFunc(s, func(m string) string {
		return styleChannel.Render(m)
	})
	s = linkRe.ReplaceAllStringFunc(s, func(m string) string {
		return styleLink.Render(m)
	})
	for i, c := range codes {
		s = strings.ReplaceAll(s, fmt.Sprintf("\x00C%d\x00", i), styleCode.Render(c.text))
	}
	return s
}

func (m *Model) systemText(msg *discordgo.Message) string {
	if msg == nil {
		return ""
	}
	who := displayUser(msg.Author)
	switch msg.Type {
	case discordgo.MessageTypeGuildMemberJoin:
		return who + " joined the server."
	case discordgo.MessageTypeChannelPinnedMessage:
		return "a message was pinned."
	case discordgo.MessageTypeChannelNameChange:
		return who + " changed the channel name to " + msg.Content + "."
	case discordgo.MessageTypeChannelIconChange:
		return who + " changed the channel icon."
	case discordgo.MessageTypeCall:
		return who + " started a call."
	case discordgo.MessageTypeRecipientAdd:
		return who + " added someone to the group."
	case discordgo.MessageTypeRecipientRemove:
		return who + " removed someone from the group."
	case discordgo.MessageTypeUserPremiumGuildSubscription,
		discordgo.MessageTypeUserPremiumGuildSubscriptionTierOne,
		discordgo.MessageTypeUserPremiumGuildSubscriptionTierTwo,
		discordgo.MessageTypeUserPremiumGuildSubscriptionTierThree:
		return who + " boosted the server!"
	case discordgo.MessageTypeThreadCreated:
		return who + " started a thread: " + msg.Content
	case discordgo.MessageTypeChannelFollowAdd:
		return "a channel was followed."
	}
	return ""
}

func (m *Model) renderMessage(msg *discordgo.Message, width int, grouped bool) []string {
	if msg == nil {
		return nil
	}
	if sys := m.systemText(msg); sys != "" {
		return []string{styleDim.Render("  " + sys)}
	}
	var lines []string
	if !grouped {
		name := displayUser(msg.Author)
		header := authorStyle(authorID(msg.Author)).Render(name)
		if msg.Author != nil && msg.Author.Bot {
			header += styleDim.Render(" [bot]")
		}
		header += "  " + styleMuted.Render(formatTime(messageTime(msg)))
		if msg.EditedTimestamp != nil {
			header += styleDim.Render(" (edited)")
		}
		lines = append(lines, lipglossMaxWidth(header, width))
		if msg.ReferencedMessage != nil {
			ref := msg.ReferencedMessage
			who := displayUser(ref.Author)
			snippet := truncatePlain(m.cleanContent(ref), max(0, width-20))
			reply := fmt.Sprintf("  ↳ replying to %s: %s", who, snippet)
			lines = append(lines, styleDim.Render(lipglossMaxWidth(reply, width)))
		}
	}

	content := m.cleanContent(msg)
	if content != "" {
		for _, line := range wrapText(content, max(1, width-2)) {
			lines = append(lines, "  "+styleInline(line))
		}
	}

	for _, a := range msg.Attachments {
		if a == nil {
			continue
		}
		kind := "file"
		ct := strings.ToLower(a.ContentType)
		switch {
		case strings.HasPrefix(ct, "image/"):
			kind = "image"
		case strings.HasPrefix(ct, "video/"):
			kind = "video"
		case strings.HasPrefix(ct, "audio/"):
			kind = "audio"
		}
		text := fmt.Sprintf("[%s] %s (%s) %s", kind, a.Filename, humanSize(a.Size), a.URL)
		for _, line := range wrapText(text, max(1, width-2)) {
			lines = append(lines, "  "+styleMuted.Render(line))
		}
	}

	for i, e := range msg.Embeds {
		if e == nil || i >= 3 {
			continue
		}
		if e.Title != "" {
			lines = append(lines, "  "+styleMuted.Render("▌ ")+styleBold.Render(truncatePlain(e.Title, max(1, width-4))))
		}
		if e.Description != "" {
			desc := e.Description
			wrapped := wrapText(desc, max(1, width-4))
			if len(wrapped) > 5 {
				wrapped = append(wrapped[:5], "…")
			}
			for _, line := range wrapped {
				lines = append(lines, "  "+styleMuted.Render("▌ ")+styleMuted.Render(line))
			}
		}
		if e.URL != "" && e.URL != e.Title {
			lines = append(lines, "  "+styleMuted.Render("▌ ")+styleLink.Render(truncatePlain(e.URL, max(1, width-4))))
		}
		if e.Image != nil && e.Image.URL != "" {
			lines = append(lines, "  "+styleMuted.Render("[embed image] ")+styleLink.Render(truncatePlain(e.Image.URL, max(1, width-18))))
		}
	}

	for _, s := range msg.StickerItems {
		if s != nil {
			lines = append(lines, "  "+styleMuted.Render("[sticker] "+s.Name))
		}
	}

	if len(msg.Reactions) > 0 {
		var parts []string
		for _, r := range msg.Reactions {
			if r == nil || r.Emoji == nil {
				continue
			}
			name := r.Emoji.Name
			if r.Emoji.ID != "" {
				name = ":" + r.Emoji.Name + ":"
			}
			parts = append(parts, fmt.Sprintf("%s %d", name, r.Count))
		}
		if len(parts) > 0 {
			lines = append(lines, "  "+styleMuted.Render(strings.Join(parts, "   ")))
		}
	}

	return lines
}

func (m *Model) refreshViewport() {
	if m.viewport.Width <= 0 {
		return
	}
	atBottom := m.viewport.AtBottom()
	content, offsets := m.renderMessages()
	m.messageOffsets = offsets
	m.viewport.SetContent(content)
	if m.loadingMsgs || atBottom {
		m.viewport.GotoBottom()
	}
}

func (m *Model) renderMessages() (string, map[string]int) {
	offsets := map[string]int{}
	if m.loadingMsgs {
		return "  " + styleMuted.Render("Loading messages..."), offsets
	}
	if m.channel() == nil {
		return "  " + styleMuted.Render("Select a channel"), offsets
	}
	if len(m.messages) == 0 {
		return "  " + styleMuted.Render("No messages yet."), offsets
	}
	width := m.viewport.Width
	if width < 1 {
		width = 1
	}
	var lines []string
	var prev *discordgo.Message
	for _, msg := range m.messages {
		if msg == nil {
			continue
		}
		grouped := sameGroup(prev, msg)
		if !grouped && len(lines) > 0 {
			lines = append(lines, "")
		}
		offsets[msg.ID] = len(lines)
		block := m.renderMessage(msg, width, grouped)
		if m.highlightID != "" && msg.ID == m.highlightID {
			for i, line := range block {
				block[i] = styleHighlight.Width(width).Render(stripANSI(line))
			}
		}
		lines = append(lines, block...)
		prev = msg
	}
	return strings.Join(lines, "\n"), offsets
}

func lipglossMaxWidth(s string, width int) string {
	if width < 1 {
		return ""
	}
	return lipgloss.NewStyle().MaxWidth(width).Render(s)
}
