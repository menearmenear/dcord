package discord

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// Resolver looks up guilds, channels, and DMs from a READY payload.
type Resolver struct {
	Guilds []*discordgo.Guild
	DMs    []*discordgo.Channel

	guildByID    map[string]*discordgo.Guild
	channelByID  map[string]*discordgo.Channel
	channelGuild map[string]*discordgo.Guild
}

// NewResolver builds lookup maps from a READY payload.
func NewResolver(ready *discordgo.Ready) *Resolver {
	r := &Resolver{
		guildByID:    map[string]*discordgo.Guild{},
		channelByID:  map[string]*discordgo.Channel{},
		channelGuild: map[string]*discordgo.Guild{},
	}
	if ready == nil {
		return r
	}
	r.Guilds = append(r.Guilds, ready.Guilds...)
	for _, g := range ready.Guilds {
		if g == nil {
			continue
		}
		r.guildByID[g.ID] = g
		for _, ch := range g.Channels {
			if ch == nil {
				continue
			}
			r.channelByID[ch.ID] = ch
			r.channelGuild[ch.ID] = g
		}
	}
	for _, ch := range ready.PrivateChannels {
		if ch == nil {
			continue
		}
		r.DMs = append(r.DMs, ch)
		r.channelByID[ch.ID] = ch
	}
	return r
}

// hiddenName is the placeholder Discord uses in READY for channels and
// categories the user cannot view.
const hiddenName = "___hidden___"

// Hidden reports whether the gateway redacted a channel's name.
func Hidden(ch *discordgo.Channel) bool {
	return ch != nil && ch.Name == hiddenName
}

// Readable reports whether dcord can display messages from the channel.
func Readable(ch *discordgo.Channel) bool {
	if ch == nil || Hidden(ch) {
		return false
	}
	switch ch.Type {
	case discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews,
		discordgo.ChannelTypeDM, discordgo.ChannelTypeGroupDM:
		return true
	}
	return false
}

// ChannelName returns "#name" for guild channels and a recipient list for DMs.
func (r *Resolver) ChannelName(ch *discordgo.Channel) string {
	if ch == nil {
		return "unknown"
	}
	switch ch.Type {
	case discordgo.ChannelTypeDM, discordgo.ChannelTypeGroupDM:
		return r.DMName(ch)
	default:
		return "#" + ch.Name
	}
}

// DMName returns the display name of a DM or group DM.
func (r *Resolver) DMName(ch *discordgo.Channel) string {
	if ch == nil {
		return "DM"
	}
	var names []string
	for _, u := range ch.Recipients {
		if u == nil {
			continue
		}
		if u.GlobalName != "" {
			names = append(names, u.GlobalName)
		} else {
			names = append(names, u.Username)
		}
	}
	if len(names) > 0 {
		return strings.Join(names, ", ")
	}
	if ch.Name != "" {
		return ch.Name
	}
	return "DM"
}

// GuildName returns the guild name for a channel, or "Direct Messages".
func (r *Resolver) GuildName(ch *discordgo.Channel) string {
	if ch == nil {
		return ""
	}
	if g := r.channelGuild[ch.ID]; g != nil {
		return g.Name
	}
	return "Direct Messages"
}

// ChannelByID returns a channel and its guild (nil for DMs).
func (r *Resolver) ChannelByID(id string) (*discordgo.Channel, *discordgo.Guild) {
	ch := r.channelByID[id]
	if ch == nil {
		return nil, nil
	}
	return ch, r.channelGuild[id]
}

// GuildByID returns a guild.
func (r *Resolver) GuildByID(id string) *discordgo.Guild {
	return r.guildByID[id]
}

// GuildChannels returns readable channels in a guild, sorted by category and
// position.
func (r *Resolver) GuildChannels(g *discordgo.Guild) []*discordgo.Channel {
	if g == nil {
		return nil
	}
	var out []*discordgo.Channel
	for _, ch := range g.Channels {
		if Readable(ch) {
			out = append(out, ch)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi, pj := categoryPos(g, out[i]), categoryPos(g, out[j])
		if pi != pj {
			return pi < pj
		}
		if out[i].Position != out[j].Position {
			return out[i].Position < out[j].Position
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func categoryPos(g *discordgo.Guild, ch *discordgo.Channel) int {
	if ch.ParentID == "" {
		return -1
	}
	for _, c := range g.Channels {
		if c.ID == ch.ParentID {
			return c.Position
		}
	}
	return -1
}

// CategoryName returns the category name for a channel, or "".
func (r *Resolver) CategoryName(g *discordgo.Guild, ch *discordgo.Channel) string {
	if g == nil || ch == nil || ch.ParentID == "" {
		return ""
	}
	for _, c := range g.Channels {
		if c.ID == ch.ParentID {
			if Hidden(c) {
				return ""
			}
			return c.Name
		}
	}
	return ""
}

// DMChannels returns DMs sorted by most recent message.
func (r *Resolver) DMChannels() []*discordgo.Channel {
	out := append([]*discordgo.Channel(nil), r.DMs...)
	sort.SliceStable(out, func(i, j int) bool {
		return SnowflakeAfter(out[i].LastMessageID, out[j].LastMessageID)
	})
	return out
}

// GuildDisplayName returns a name for menus.
func GuildDisplayName(g *discordgo.Guild) string {
	if g == nil {
		return ""
	}
	if g.Name != "" {
		return g.Name
	}
	return g.ID
}

// ChannelPath returns a human-readable "Guild / #channel" path.
func (r *Resolver) ChannelPath(ch *discordgo.Channel) string {
	if ch == nil {
		return "unknown"
	}
	if ch.Type == discordgo.ChannelTypeDM || ch.Type == discordgo.ChannelTypeGroupDM {
		return "Direct Messages / " + r.DMName(ch)
	}
	return r.GuildName(ch) + " / " + r.ChannelName(ch)
}

// AmbiguousError is returned when a name matches multiple channels/guilds.
type AmbiguousError struct {
	What    string
	Matches []string
}

func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("%s matches multiple targets: %s", e.What, strings.Join(e.Matches, ", "))
}

// FindGuild resolves a guild by ID, exact name, or unique partial name.
func (r *Resolver) FindGuild(query string) (*discordgo.Guild, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, fmt.Errorf("empty guild name")
	}
	if g := r.guildByID[q]; g != nil {
		return g, nil
	}
	var exact, partial []*discordgo.Guild
	for _, g := range r.Guilds {
		if g == nil {
			continue
		}
		if strings.EqualFold(g.Name, q) {
			exact = append(exact, g)
		} else if strings.Contains(strings.ToLower(g.Name), strings.ToLower(q)) {
			partial = append(partial, g)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return nil, &AmbiguousError{What: "guild " + q, Matches: guildNames(exact)}
	}
	if len(partial) == 1 {
		return partial[0], nil
	}
	if len(partial) > 1 {
		return nil, &AmbiguousError{What: "guild " + q, Matches: guildNames(partial)}
	}
	return nil, fmt.Errorf("no guild matching %q", q)
}

func guildNames(gs []*discordgo.Guild) []string {
	out := make([]string, 0, len(gs))
	for _, g := range gs {
		out = append(out, fmt.Sprintf("%s (%s)", g.Name, g.ID))
	}
	sort.Strings(out)
	return out
}

// FindChannel resolves a channel by ID, "guild/#channel", "#channel", or a DM
// recipient name.
func (r *Resolver) FindChannel(query string) (*discordgo.Channel, *discordgo.Guild, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil, fmt.Errorf("empty channel name")
	}
	if ch, g := r.ChannelByID(q); ch != nil {
		return ch, g, nil
	}

	if strings.Contains(q, "/") {
		parts := strings.SplitN(q, "/", 2)
		g, err := r.FindGuild(parts[0])
		if err != nil {
			return nil, nil, err
		}
		ch, err := r.findInGuild(g, parts[1])
		if err != nil {
			return nil, nil, err
		}
		return ch, g, nil
	}

	q = strings.TrimPrefix(q, "#")
	q = strings.TrimPrefix(q, "@")

	var matches []*discordgo.Channel
	for _, ch := range r.channelByID {
		if !Readable(ch) {
			continue
		}
		if channelMatches(r, ch, q) {
			matches = append(matches, ch)
		}
	}
	if len(matches) == 1 {
		ch := matches[0]
		return ch, r.channelGuild[ch.ID], nil
	}
	if len(matches) > 1 {
		var labels []string
		for _, ch := range matches {
			labels = append(labels, fmt.Sprintf("%s (%s)", r.ChannelPath(ch), ch.ID))
		}
		sort.Strings(labels)
		return nil, nil, &AmbiguousError{What: "channel " + q, Matches: labels}
	}
	return nil, nil, fmt.Errorf("no channel matching %q (try guild/#channel or the channel ID)", q)
}

func (r *Resolver) findInGuild(g *discordgo.Guild, query string) (*discordgo.Channel, error) {
	q := strings.TrimSpace(query)
	q = strings.TrimPrefix(q, "#")
	for _, ch := range g.Channels {
		if ch.ID == q && Readable(ch) {
			return ch, nil
		}
	}
	var matches []*discordgo.Channel
	for _, ch := range g.Channels {
		if Readable(ch) && channelMatches(r, ch, q) {
			matches = append(matches, ch)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		var labels []string
		for _, ch := range matches {
			labels = append(labels, fmt.Sprintf("#%s (%s)", ch.Name, ch.ID))
		}
		sort.Strings(labels)
		return nil, &AmbiguousError{What: "channel " + q, Matches: labels}
	}
	return nil, fmt.Errorf("no channel matching %q in %s", q, g.Name)
}

func channelMatches(r *Resolver, ch *discordgo.Channel, q string) bool {
	if strings.EqualFold(ch.Name, q) {
		return true
	}
	if ch.Type == discordgo.ChannelTypeDM || ch.Type == discordgo.ChannelTypeGroupDM {
		for _, u := range ch.Recipients {
			if u == nil {
				continue
			}
			if strings.EqualFold(u.Username, q) || strings.EqualFold(u.GlobalName, q) {
				return true
			}
		}
	}
	return false
}

// SnowflakeAfter reports whether snowflake a is newer than b.
func SnowflakeAfter(a, b string) bool {
	ai, aerr := strconv.ParseUint(a, 10, 64)
	bi, berr := strconv.ParseUint(b, 10, 64)
	if aerr != nil {
		return false
	}
	if berr != nil {
		return true
	}
	return ai > bi
}
