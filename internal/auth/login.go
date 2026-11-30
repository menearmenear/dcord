package auth

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"dcord/internal/config"
	"golang.org/x/term"
)

// Session is a validated Discord account and its token.
type Session struct {
	Token string
	User  *User
}

// LoginOptions controls the interactive login flow.
type LoginOptions struct {
	Token       string
	NoDetect    bool
	Verbose     bool
	Interactive bool
	In          io.Reader
	Out         io.Writer
	Err         io.Writer
}

func (o *LoginOptions) defaults() {
	if o.In == nil {
		o.In = os.Stdin
	}
	if o.Out == nil {
		o.Out = os.Stdout
	}
	if o.Err == nil {
		o.Err = os.Stderr
	}
	if !o.Interactive {
		if f, ok := o.In.(*os.File); ok {
			o.Interactive = term.IsTerminal(int(f.Fd()))
		}
	}
}

// Ensure returns a working session, reusing the saved token when possible.
// If the saved token has expired, it falls back to auto-detection.
func Ensure(ctx context.Context, opts LoginOptions) (*Session, error) {
	opts.defaults()
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	token := config.TokenFromEnv()
	fromEnv := token != ""
	if token == "" {
		token = cfg.Token
	}
	if token != "" {
		vctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		u, err := Validate(vctx, token)
		cancel()
		if err == nil {
			if !fromEnv && (cfg.UserID != u.ID || cfg.Username != u.Username || cfg.GlobalName != u.GlobalName) {
				cfg.UserID, cfg.Username, cfg.GlobalName = u.ID, u.Username, u.GlobalName
				_ = config.Save(cfg)
			}
			return &Session{Token: token, User: u}, nil
		}
		if !errors.Is(err, ErrInvalidToken) {
			return nil, err
		}
		if opts.Interactive {
			fmt.Fprintln(opts.Err, "Saved token is no longer valid; looking for a fresh one...")
		}
	}
	return Login(ctx, opts)
}

// Login finds or asks for a token, validates it, and saves it.
func Login(ctx context.Context, opts LoginOptions) (*Session, error) {
	opts.defaults()

	// Explicit token wins.
	if opts.Token != "" {
		u, err := Validate(ctx, strings.TrimSpace(opts.Token))
		if err != nil {
			return nil, err
		}
		s := &Session{Token: strings.TrimSpace(opts.Token), User: u}
		if err := saveSession(s); err != nil {
			return nil, err
		}
		fmt.Fprintf(opts.Out, "Logged in as %s (%s)\n", u.DisplayName(), u.ID)
		return s, nil
	}

	// A token from the environment is convenient for scripts and CI.
	if token := config.TokenFromEnv(); token != "" {
		u, err := Validate(ctx, token)
		if err == nil {
			fmt.Fprintf(opts.Out, "Logged in as %s (%s) using environment token\n", u.DisplayName(), u.ID)
			return &Session{Token: token, User: u}, nil
		}
		if !errors.Is(err, ErrInvalidToken) {
			return nil, err
		}
		if opts.Interactive {
			fmt.Fprintln(opts.Err, "Token from environment was rejected; falling back to auto-detection.")
		}
	}

	var found []Found
	if !opts.NoDetect {
		if opts.Interactive {
			fmt.Fprintln(opts.Out, "Looking for Discord tokens in local app data...")
		}
		res, err := Detect(ctx, func(msg string) {
			if opts.Interactive {
				fmt.Fprintln(opts.Out, msg)
			}
		})
		if err != nil {
			return nil, err
		}
		if opts.Verbose {
			for _, e := range res.Errors {
				fmt.Fprintln(opts.Err, "scan:", e)
			}
		}
		found = res.Found
	}

	if len(found) > 0 {
		chosen, err := chooseFound(found, opts)
		if err != nil {
			return nil, err
		}
		if err := saveSession(&Session{Token: chosen.Token, User: chosen.User}); err != nil {
			return nil, err
		}
		fmt.Fprintf(opts.Out, "Logged in as %s (%s) from %s\n", chosen.User.DisplayName(), chosen.User.ID, chosen.Source.Candidate.Label)
		return &Session{Token: chosen.Token, User: chosen.User}, nil
	}

	if !opts.Interactive {
		return nil, errors.New("no valid Discord token found; run `dcord login` in a terminal or set DCORD_TOKEN")
	}

	fmt.Fprintln(opts.Out, "No valid token found automatically.")
	fmt.Fprintln(opts.Out, "Note: user-token clients are against Discord's ToS; use at your own risk.")
	fmt.Fprintln(opts.Out, "")
	fmt.Fprintln(opts.Out, "How to get a token:")
	fmt.Fprintln(opts.Out, "  1. Open Discord and press Ctrl+Shift+I")
	fmt.Fprintln(opts.Out, "  2. Application -> Local Storage -> https://discord.com")
	fmt.Fprintln(opts.Out, "  3. Copy the value of the `token` key")
	fmt.Fprintln(opts.Out, "")

	for attempt := 0; attempt < 3; attempt++ {
		token, err := promptToken(opts)
		if err != nil {
			return nil, err
		}
		if token == "" {
			continue
		}
		u, err := Validate(ctx, token)
		if err == nil {
			s := &Session{Token: token, User: u}
			if err := saveSession(s); err != nil {
				return nil, err
			}
			fmt.Fprintf(opts.Out, "Logged in as %s (%s)\n", u.DisplayName(), u.ID)
			return s, nil
		}
		if errors.Is(err, ErrInvalidToken) {
			fmt.Fprintln(opts.Err, "That token was rejected. Check that you copied the whole value.")
			continue
		}
		return nil, err
	}
	return nil, errors.New("no valid token provided")
}

func saveSession(s *Session) error {
	return config.Save(&config.Config{
		Token:      s.Token,
		UserID:     s.User.ID,
		Username:   s.User.Username,
		GlobalName: s.User.GlobalName,
	})
}

func chooseFound(found []Found, opts LoginOptions) (Found, error) {
	if len(found) == 1 {
		return found[0], nil
	}
	if !opts.Interactive {
		// Deterministic and script-friendly: first store in priority order.
		return found[0], nil
	}
	fmt.Fprintf(opts.Out, "Found %d Discord accounts:\n", len(found))
	for i, f := range found {
		fmt.Fprintf(opts.Out, "  %d) %s (%s) - %s\n", i+1, f.User.DisplayName(), f.User.ID, f.Source.Candidate.Label)
	}
	for {
		fmt.Fprintf(opts.Out, "Use which account? [1-%d]: ", len(found))
		line, err := readLine(opts.In)
		if err != nil {
			return Found{}, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			return found[0], nil
		}
		n, err := strconv.Atoi(line)
		if err == nil && n >= 1 && n <= len(found) {
			return found[n-1], nil
		}
		fmt.Fprintln(opts.Err, "Enter a number from the list.")
	}
}

func promptToken(opts LoginOptions) (string, error) {
	fmt.Fprint(opts.Out, "Discord token (hidden): ")
	if f, ok := opts.In.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(opts.Out)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(b)), nil
	}
	line, err := readLine(opts.In)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func readLine(r io.Reader) (string, error) {
	br, ok := r.(*bufio.Reader)
	if !ok {
		br = bufio.NewReader(r)
	}
	line, err := br.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
