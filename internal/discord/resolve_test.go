package discord

import (
	"testing"

	"github.com/bwmarrin/discordgo"
)

func testReady() *discordgo.Ready {
	return &discordgo.Ready{
		Guilds: []*discordgo.Guild{
			{
				ID:   "100",
				Name: "Alpha",
				Channels: []*discordgo.Channel{
					{ID: "200", GuildID: "100", Name: "General", Type: discordgo.ChannelTypeGuildCategory, Position: 1},
					{ID: "201", GuildID: "100", Name: "chat", Type: discordgo.ChannelTypeGuildText, ParentID: "200", Position: 2},
					{ID: "202", GuildID: "100", Name: "announce", Type: discordgo.ChannelTypeGuildNews, ParentID: "200", Position: 1},
					{ID: "203", GuildID: "100", Name: "voice", Type: discordgo.ChannelTypeGuildVoice, ParentID: "200", Position: 3},
					{ID: "204", GuildID: "100", Name: hiddenName, Type: discordgo.ChannelTypeGuildText, Position: 0},
				},
			},
			{
				ID:   "101",
				Name: "Beta",
				Channels: []*discordgo.Channel{
					{ID: "300", GuildID: "101", Name: "general", Type: discordgo.ChannelTypeGuildText},
				},
			},
		},
		PrivateChannels: []*discordgo.Channel{
			{
				ID:   "400",
				Type: discordgo.ChannelTypeDM,
				Recipients: []*discordgo.User{
					{ID: "500", Username: "friend", GlobalName: "Friend"},
				},
			},
		},
	}
}

func TestGuildChannelsFiltersAndSorts(t *testing.T) {
	r := NewResolver(testReady())
	chs := r.GuildChannels(r.GuildByID("100"))
	if len(chs) != 2 {
		t.Fatalf("got %d channels, want 2: %+v", len(chs), chs)
	}
	if chs[0].Name != "announce" || chs[1].Name != "chat" {
		t.Fatalf("unexpected order: %s, %s", chs[0].Name, chs[1].Name)
	}
	for _, ch := range chs {
		if Hidden(ch) {
			t.Fatalf("hidden channel leaked into results: %s", ch.ID)
		}
	}
}

func TestFindGuildAndChannel(t *testing.T) {
	r := NewResolver(testReady())

	if g, err := r.FindGuild("alpha"); err != nil || g.ID != "100" {
		t.Fatalf("FindGuild(alpha) = %v, %v", g, err)
	}
	if g, err := r.FindGuild("bet"); err != nil || g.ID != "101" {
		t.Fatalf("FindGuild(bet) = %v, %v", g, err)
	}

	ch, g, err := r.FindChannel("Alpha/#chat")
	if err != nil || ch.ID != "201" || g.ID != "100" {
		t.Fatalf("FindChannel(Alpha/#chat) = %v, %v, %v", ch, g, err)
	}
	if _, _, err := r.FindChannel("Alpha/#missing"); err == nil {
		t.Fatal("expected an error for a missing channel")
	}
	if _, _, err := r.FindChannel(hiddenName); err == nil {
		t.Fatal("hidden channels should not resolve")
	}

	dm, _, err := r.FindChannel("friend")
	if err != nil || dm.ID != "400" {
		t.Fatalf("FindChannel(friend) = %v, %v", dm, err)
	}
}

func TestGuildChannelsCategoryName(t *testing.T) {
	r := NewResolver(testReady())
	g := r.GuildByID("100")
	ch, _ := r.ChannelByID("201")
	if got := r.CategoryName(g, ch); got != "General" {
		t.Fatalf("CategoryName = %q", got)
	}
	hidden, _ := r.ChannelByID("204")
	if got := r.CategoryName(g, hidden); got != "" {
		t.Fatalf("hidden category name = %q", got)
	}
}

func TestSnowflakeAfter(t *testing.T) {
	if !SnowflakeAfter("20", "10") {
		t.Fatal("20 should be after 10")
	}
	if SnowflakeAfter("10", "20") {
		t.Fatal("10 should not be after 20")
	}
	if SnowflakeAfter("bad", "10") {
		t.Fatal("invalid snowflakes should not compare as newer")
	}
}

func TestChannelPathForDM(t *testing.T) {
	r := NewResolver(testReady())
	ch, _ := r.ChannelByID("400")
	if got := r.ChannelPath(ch); got != "Direct Messages / Friend" {
		t.Fatalf("ChannelPath = %q", got)
	}
}
