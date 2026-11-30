// Package app implements dcord's command line interface.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"dcord/internal/auth"
	"dcord/internal/config"
	"dcord/internal/discord"
	"github.com/bwmarrin/discordgo"
)

// Version is set at build time.
var Version = "dev"

const usage = `dcord - a terminal Discord client

Usage:
  dcord                         open the TUI
  dcord login [--token TOKEN]   find or paste a Discord token
  dcord logout                  remove the saved token
  dcord whoami                  show the logged-in account
  dcord guilds                  list servers
  dcord channels [server]       list text channels
  dcord mentions [-n N]         show recent mentions
  dcord read <channel> [-n N]   print recent messages
  dcord send <channel> <text>   send a message
  dcord watch <channel>         follow a channel live
  dcord version                 print the version

Channel can be an ID, "#name", "Server/#name", or a DM recipient.
Options:
  --json    machine-readable output (where supported)
  --token   token for "dcord login" (prefer DCORD_TOKEN)
`

// Run dispatches a command.
func Run(args []string) error {
	if len(args) == 0 {
		return runTUI()
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	case "version", "-v", "--version":
		fmt.Println("dcord", Version)
		return nil
	case "login":
		return cmdLogin(args[1:])
	case "logout":
		return cmdLogout()
	case "whoami":
		return cmdWhoami(args[1:])
	case "guilds", "servers":
		return cmdGuilds(args[1:])
	case "channels":
		return cmdChannels(args[1:])
	case "mentions":
		return cmdMentions(args[1:])
	case "read":
		return cmdRead(args[1:])
	case "send":
		return cmdSend(args[1:])
	case "watch":
		return cmdWatch(args[1:])
	default:
		return fmt.Errorf("unknown command %q (try `dcord help`)", args[0])
	}
}

func loginOptions() auth.LoginOptions {
	return auth.LoginOptions{
		Interactive: true,
		In:          os.Stdin,
		Out:         os.Stdout,
		Err:         os.Stderr,
	}
}

func ensureSession(ctx context.Context) (*auth.Session, error) {
	return auth.Ensure(ctx, loginOptions())
}

func cmdLogin(args []string) error {
	fs := newFlagSet("login")
	token := fs.String("token", "", "Discord user token")
	noDetect := fs.Bool("no-detect", false, "skip scanning local app data")
	verbose := fs.Bool("verbose", false, "show token-scan errors")
	if err := parseArgs(fs, args); err != nil {
		return err
	}
	opts := loginOptions()
	opts.Token = *token
	opts.NoDetect = *noDetect
	opts.Verbose = *verbose
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	_, err := auth.Login(ctx, opts)
	return err
}

func cmdLogout() error {
	if err := config.Remove(); err != nil {
		return err
	}
	fmt.Println("logged out")
	return nil
}

func cmdWhoami(args []string) error {
	fs := newFlagSet("whoami")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseArgs(fs, args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	sess, err := ensureSession(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(map[string]string{
			"id":          sess.User.ID,
			"username":    sess.User.Username,
			"global_name": sess.User.GlobalName,
		})
	}
	fmt.Printf("%s (%s)\n", sess.User.DisplayName(), sess.User.Handle())
	fmt.Printf("id: %s\n", sess.User.ID)
	return nil
}

func cmdGuilds(args []string) error {
	fs := newFlagSet("guilds")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseArgs(fs, args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	sess, err := ensureSession(ctx)
	if err != nil {
		return err
	}
	c, err := discord.New(sess.Token)
	if err != nil {
		return err
	}
	guilds, err := c.UserGuilds(200, "", "", false, discordgo.WithContext(ctx))
	if err != nil {
		return err
	}
	sort.SliceStable(guilds, func(i, j int) bool {
		return strings.ToLower(guilds[i].Name) < strings.ToLower(guilds[j].Name)
	})
	if *asJSON {
		return printJSON(guilds)
	}
	fmt.Printf("%-20s  %s\n", "ID", "NAME")
	for _, g := range guilds {
		fmt.Printf("%-20s  %s\n", g.ID, g.Name)
	}
	return nil
}

func cmdChannels(args []string) error {
	fs := newFlagSet("channels")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseArgs(fs, args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sess, err := ensureSession(ctx)
	if err != nil {
		return err
	}
	c, err := discord.New(sess.Token)
	if err != nil {
		return err
	}
	if fs.NArg() == 0 {
		guilds, err := c.UserGuilds(200, "", "", false, discordgo.WithContext(ctx))
		if err != nil {
			return err
		}
		sort.SliceStable(guilds, func(i, j int) bool {
			return strings.ToLower(guilds[i].Name) < strings.ToLower(guilds[j].Name)
		})
		if *asJSON {
			return printJSON(guilds)
		}
		fmt.Println("servers (pass one to `dcord channels`):")
		for _, g := range guilds {
			fmt.Printf("%-20s  %s\n", g.ID, g.Name)
		}
		return nil
	}
	guild, err := findUserGuild(ctx, c, fs.Arg(0))
	if err != nil {
		return err
	}
	channels, err := c.GuildChannels(guild.ID, discordgo.WithContext(ctx))
	if err != nil {
		return err
	}
	sort.SliceStable(channels, func(i, j int) bool {
		if channels[i].Position != channels[j].Position {
			return channels[i].Position < channels[j].Position
		}
		return channels[i].Name < channels[j].Name
	})
	type row struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Type     string `json:"type"`
		Category string `json:"category,omitempty"`
	}
	var rows []row
	catNames := map[string]string{}
	for _, ch := range channels {
		if ch.Type == discordgo.ChannelTypeGuildCategory {
			catNames[ch.ID] = ch.Name
		}
	}
	for _, ch := range channels {
		if !discord.Readable(ch) {
			continue
		}
		rows = append(rows, row{
			ID:       ch.ID,
			Name:     "#" + ch.Name,
			Type:     channelTypeName(ch.Type),
			Category: catNames[ch.ParentID],
		})
	}
	if *asJSON {
		return printJSON(rows)
	}
	fmt.Printf("%s\n", guild.Name)
	fmt.Printf("%-20s  %-24s  %-10s  %s\n", "ID", "CHANNEL", "TYPE", "CATEGORY")
	for _, r := range rows {
		fmt.Printf("%-20s  %-24s  %-10s  %s\n", r.ID, r.Name, r.Type, r.Category)
	}
	return nil
}

func cmdMentions(args []string) error {
	fs := newFlagSet("mentions")
	limit := fs.Int("n", 20, "number of mentions (max 100)")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseArgs(fs, args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	sess, err := ensureSession(ctx)
	if err != nil {
		return err
	}
	c, err := discord.New(sess.Token)
	if err != nil {
		return err
	}
	msgs, err := c.UserMentions(ctx, *limit)
	if err != nil {
		return err
	}
	info := resolveMentionInfo(ctx, c, msgs)
	if *asJSON {
		type out struct {
			ID          string `json:"id"`
			GuildID     string `json:"guild_id,omitempty"`
			GuildName   string `json:"guild_name"`
			ChannelID   string `json:"channel_id"`
			ChannelName string `json:"channel_name"`
			Author      string `json:"author"`
			Content     string `json:"content"`
			Timestamp   string `json:"timestamp"`
		}
		var rows []out
		for _, m := range msgs {
			r := info[m.ID]
			rows = append(rows, out{
				ID:          m.ID,
				GuildID:     m.GuildID,
				GuildName:   r.guild,
				ChannelID:   m.ChannelID,
				ChannelName: r.channel,
				Author:      displayName(m.Author),
				Content:     m.Content,
				Timestamp:   m.Timestamp.Format(time.RFC3339),
			})
		}
		return printJSON(rows)
	}
	if len(msgs) == 0 {
		fmt.Println("no recent mentions")
		return nil
	}
	for _, m := range msgs {
		r := info[m.ID]
		when := m.Timestamp.Local().Format("2006-01-02 15:04")
		content := strings.ReplaceAll(strings.TrimSpace(m.Content), "\n", " ")
		if content == "" {
			content = messageSummary(m)
		}
		content = truncate(content, 160)
		fmt.Printf("%s  %s / %s  %s: %s\n", when, r.guild, r.channel, displayName(m.Author), content)
	}
	return nil
}

type mentionInfo struct {
	guild   string
	channel string
}

func resolveMentionInfo(ctx context.Context, c *discord.Client, msgs []*discordgo.Message) map[string]mentionInfo {
	out := map[string]mentionInfo{}
	guildIDs := map[string]bool{}
	channelIDs := map[string]bool{}
	for _, m := range msgs {
		if m.GuildID != "" {
			guildIDs[m.GuildID] = true
		} else if m.ChannelID != "" {
			channelIDs[m.ChannelID] = true
		}
	}
	guildNames := map[string]string{}
	channelNames := map[string]string{}
	if len(guildIDs) > 0 {
		guilds, err := c.UserGuilds(200, "", "", false, discordgo.WithContext(ctx))
		if err == nil {
			for _, g := range guilds {
				guildNames[g.ID] = g.Name
			}
		}
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		var mu sync.Mutex
		for id := range guildIDs {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				chs, err := c.GuildChannels(id, discordgo.WithContext(ctx))
				if err != nil {
					return
				}
				mu.Lock()
				for _, ch := range chs {
					channelNames[ch.ID] = "#" + ch.Name
				}
				mu.Unlock()
			}(id)
		}
		wg.Wait()
	}
	for id := range channelIDs {
		ch, err := c.Channel(id, discordgo.WithContext(ctx))
		if err == nil {
			channelNames[id] = dmChannelName(ch)
		}
	}
	for _, m := range msgs {
		g := guildNames[m.GuildID]
		if g == "" {
			g = "Direct Messages"
		}
		ch := channelNames[m.ChannelID]
		if ch == "" {
			ch = "unknown channel"
		}
		out[m.ID] = mentionInfo{guild: g, channel: ch}
	}
	return out
}

func cmdRead(args []string) error {
	fs := newFlagSet("read")
	n := fs.Int("n", 30, "number of messages (max 100)")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseArgs(fs, args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("usage: dcord read <channel> [-n N]")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	sess, err := ensureSession(ctx)
	if err != nil {
		return err
	}
	c, err := connect(ctx, sess.Token)
	if err != nil {
		return err
	}
	defer c.Close()
	r := discord.NewResolver(c.Ready())
	ch, _, err := r.FindChannel(fs.Arg(0))
	if err != nil {
		return err
	}
	msgs, err := c.Messages(ctx, ch.ID, *n, "", "", "")
	if err != nil {
		return err
	}
	reverse(msgs)
	if *asJSON {
		return printJSON(msgs)
	}
	fmt.Printf("%s\n", r.ChannelPath(ch))
	for _, m := range msgs {
		printMessage(m)
	}
	return nil
}

func cmdSend(args []string) error {
	fs := newFlagSet("send")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseArgs(fs, args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("usage: dcord send <channel> <message>")
	}
	content := strings.Join(fs.Args()[1:], " ")
	if content == "" {
		if stat, _ := os.Stdin.Stat(); stat != nil && (stat.Mode()&os.ModeCharDevice) == 0 {
			b, err := io.ReadAll(os.Stdin)
			if err != nil {
				return err
			}
			content = strings.TrimRight(string(b), "\n")
		}
	}
	if strings.TrimSpace(content) == "" {
		return errors.New("message is empty")
	}
	if len(content) > 2000 {
		return errors.New("message is longer than Discord's 2000 character limit")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	sess, err := ensureSession(ctx)
	if err != nil {
		return err
	}
	c, err := connect(ctx, sess.Token)
	if err != nil {
		return err
	}
	defer c.Close()
	r := discord.NewResolver(c.Ready())
	ch, _, err := r.FindChannel(fs.Arg(0))
	if err != nil {
		return err
	}
	msg, err := c.Send(ctx, ch.ID, content)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(msg)
	}
	fmt.Printf("sent to %s (%s)\n", r.ChannelPath(ch), msg.ID)
	return nil
}

func cmdWatch(args []string) error {
	fs := newFlagSet("watch")
	n := fs.Int("n", 15, "initial messages to print")
	asJSON := fs.Bool("json", false, "newline-delimited JSON")
	if err := parseArgs(fs, args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("usage: dcord watch <channel>")
	}
	ctx, stop := signalContext()
	defer stop()
	sess, err := ensureSession(ctx)
	if err != nil {
		return err
	}
	c, err := connect(ctx, sess.Token)
	if err != nil {
		return err
	}
	defer c.Close()
	r := discord.NewResolver(c.Ready())
	ch, _, err := r.FindChannel(fs.Arg(0))
	if err != nil {
		return err
	}
	events := make(chan *discordgo.Message, 100)
	c.AddHandler(func(s *discordgo.Session, m *discordgo.MessageCreate) {
		if m.ChannelID == ch.ID {
			select {
			case events <- m.Message:
			default:
			}
		}
	})
	msgs, err := c.Messages(ctx, ch.ID, *n, "", "", "")
	if err == nil {
		reverse(msgs)
		if !*asJSON {
			fmt.Printf("watching %s (Ctrl+C to stop)\n", r.ChannelPath(ch))
		}
		for _, m := range msgs {
			if *asJSON {
				printJSONLine(m)
			} else {
				printMessage(m)
			}
		}
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case m := <-events:
			if *asJSON {
				printJSONLine(m)
			} else {
				printMessage(m)
			}
		}
	}
}

func connect(ctx context.Context, token string) (*discord.Client, error) {
	c, err := discord.New(token)
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if err := c.Connect(cctx); err != nil {
		c.Close()
		return nil, fmt.Errorf("connect: %w", err)
	}
	return c, nil
}

func findUserGuild(ctx context.Context, c *discord.Client, query string) (*discordgo.UserGuild, error) {
	guilds, err := c.UserGuilds(200, "", "", false, discordgo.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	for _, g := range guilds {
		if g.ID == query {
			return g, nil
		}
	}
	var exact, partial []*discordgo.UserGuild
	for _, g := range guilds {
		if strings.EqualFold(g.Name, query) {
			exact = append(exact, g)
		} else if strings.Contains(strings.ToLower(g.Name), strings.ToLower(query)) {
			partial = append(partial, g)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(partial) == 1 {
		return partial[0], nil
	}
	if len(exact)+len(partial) > 1 {
		var names []string
		for _, g := range append(exact, partial...) {
			names = append(names, fmt.Sprintf("%s (%s)", g.Name, g.ID))
		}
		sort.Strings(names)
		return nil, fmt.Errorf("server %q is ambiguous: %s", query, strings.Join(names, ", "))
	}
	return nil, fmt.Errorf("no server matching %q", query)
}

func channelTypeName(t discordgo.ChannelType) string {
	switch t {
	case discordgo.ChannelTypeGuildText:
		return "text"
	case discordgo.ChannelTypeGuildNews:
		return "announcement"
	case discordgo.ChannelTypeDM:
		return "dm"
	case discordgo.ChannelTypeGroupDM:
		return "group-dm"
	default:
		return "other"
	}
}

func dmChannelName(ch *discordgo.Channel) string {
	if ch == nil {
		return "DM"
	}
	var names []string
	for _, u := range ch.Recipients {
		if u == nil {
			continue
		}
		names = append(names, displayName(u))
	}
	if len(names) > 0 {
		return strings.Join(names, ", ")
	}
	if ch.Name != "" {
		return ch.Name
	}
	return "DM"
}

func displayName(u *discordgo.User) string {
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

func messageSummary(m *discordgo.Message) string {
	if len(m.Attachments) > 0 {
		return "[attachment] " + m.Attachments[0].Filename
	}
	if len(m.Embeds) > 0 && m.Embeds[0].Title != "" {
		return "[embed] " + m.Embeds[0].Title
	}
	return "[no text]"
}

func printMessage(m *discordgo.Message) {
	content := strings.TrimRight(m.Content, "\n")
	if content == "" {
		content = messageSummary(m)
	}
	when := m.Timestamp.Local().Format("15:04")
	lines := strings.Split(content, "\n")
	fmt.Printf("[%s] %s: %s\n", when, displayName(m.Author), lines[0])
	for _, line := range lines[1:] {
		fmt.Printf("    %s\n", line)
	}
	for _, a := range m.Attachments {
		fmt.Printf("    [attachment] %s %s\n", a.Filename, a.URL)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func reverse(msgs []*discordgo.Message) {
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
}

func printJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

func printJSONLine(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	fmt.Println(string(b))
}
