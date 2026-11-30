package app

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"dcord/internal/discord"
	"dcord/internal/tui"
	"github.com/bwmarrin/discordgo"
	tea "github.com/charmbracelet/bubbletea"
)

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

// parseArgs parses flags even when they appear after positional arguments,
// matching the usage examples.
func parseArgs(fs *flag.FlagSet, args []string) error {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if strings.Contains(name, "=") {
				continue
			}
			f := fs.Lookup(name)
			if f == nil {
				continue
			}
			if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
				continue
			}
			if i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, a)
	}
	return fs.Parse(append(flags, positional...))
}

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func runTUI() error {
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

	events := make(chan tea.Msg, 512)
	send := func(msg tea.Msg) {
		select {
		case events <- msg:
		default:
		}
	}

	c.AddHandler(func(s *discordgo.Session, m *discordgo.MessageCreate) {
		if m != nil && m.Message != nil {
			send(tui.MessageCreateMsg{Message: m.Message})
		}
	})
	c.AddHandler(func(s *discordgo.Session, m *discordgo.MessageUpdate) {
		if m != nil && m.Message != nil {
			send(tui.MessageUpdateMsg{Message: m.Message})
		}
	})
	c.AddHandler(func(s *discordgo.Session, m *discordgo.MessageDelete) {
		if m != nil {
			send(tui.MessageDeleteMsg{MessageID: m.ID, ChannelID: m.ChannelID})
		}
	})
	c.AddHandler(func(s *discordgo.Session, e *discordgo.Event) {
		if e == nil {
			return
		}
		if e.Type == "READY" {
			if states, err := discord.ParseReadStates(e.RawData); err == nil {
				out := make(map[string]discord.ReadState, len(states))
				for id, rs := range states {
					out[id] = *rs
				}
				send(tui.ReadStatesMsg{States: out})
			}
		}
		if ack, ok := discord.ParseAck(e); ok {
			send(tui.AckEventMsg{Event: ack})
		}
	})
	c.AddHandler(func(s *discordgo.Session, _ *discordgo.Connect) {
		send(tui.ConnectionMsg{Connected: true})
	})
	c.AddHandler(func(s *discordgo.Session, _ *discordgo.Disconnect) {
		send(tui.ConnectionMsg{Connected: false})
	})

	p := tea.NewProgram(tui.New(c, events), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		return err
	}
	return nil
}
