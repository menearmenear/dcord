package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ErrInvalidToken means Discord rejected the token.
var ErrInvalidToken = errors.New("invalid or expired token")

const userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) discord/1.0.171 Chrome/128.0.6613.186 Electron/32.2.7 Safari/537.36"

var superProperties = base64.StdEncoding.EncodeToString([]byte(`{"os":"Linux","browser":"Discord Client","release_channel":"stable","client_version":"1.0.171","os_version":"6.0","os_arch":"x64","app_arch":"x64","system_locale":"en-US","client_build_number":380000,"native_build_number":55000,"client_event_source":null}`))

var httpClient = &http.Client{Timeout: 20 * time.Second}

// Validate checks a token against /users/@me and returns the account.
func Validate(ctx context.Context, token string) (*User, error) {
	if !LooksLikeToken(token) {
		return nil, ErrInvalidToken
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://discord.com/api/v9/users/@me", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", token)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("X-Discord-Locale", "en-US")
	req.Header.Set("X-Super-Properties", superProperties)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contact Discord: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch resp.StatusCode {
	case http.StatusOK:
		var u User
		if err := json.Unmarshal(body, &u); err != nil {
			return nil, fmt.Errorf("decode user: %w", err)
		}
		if u.ID == "" {
			return nil, errors.New("Discord returned an empty user")
		}
		return &u, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, ErrInvalidToken
	case http.StatusTooManyRequests:
		return nil, errors.New("Discord rate limited the token check; try again shortly")
	default:
		return nil, fmt.Errorf("Discord returned %s: %s", resp.Status, truncate(string(body), 120))
	}
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// Found is a validated token.
type Found struct {
	Token  string
	User   *User
	Source Source
}

// DetectResult is the outcome of scanning local token stores.
type DetectResult struct {
	Found   []Found
	Scanned int
	Errors  []error
}

// Detect scans local Discord clients and browsers, then validates every token
// it finds. Tokens are never printed.
func Detect(ctx context.Context, progress func(string)) (*DetectResult, error) {
	sources, scanErrs := CollectTokens()
	res := &DetectResult{Scanned: len(sources), Errors: scanErrs}
	if len(sources) == 0 {
		return res, nil
	}
	if progress != nil {
		progress(fmt.Sprintf("Found %d token(s) in local app data; validating...", len(sources)))
	}

	type result struct {
		found *Found
		err   error
	}
	results := make([]result, len(sources))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, src := range sources {
		wg.Add(1)
		go func(i int, src Source) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			vctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			u, err := Validate(vctx, src.Token)
			if err != nil {
				if !errors.Is(err, ErrInvalidToken) {
					results[i].err = err
				}
				return
			}
			results[i].found = &Found{Token: src.Token, User: u, Source: src}
		}(i, src)
	}
	wg.Wait()

	seenUser := map[string]bool{}
	for _, r := range results {
		if r.err != nil {
			res.Errors = append(res.Errors, r.err)
		}
		if r.found == nil || seenUser[r.found.User.ID] {
			continue
		}
		seenUser[r.found.User.ID] = true
		res.Found = append(res.Found, *r.found)
	}
	return res, nil
}
