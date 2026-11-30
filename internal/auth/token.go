// Package auth finds, validates, and stores Discord user tokens.
package auth

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

// tokenRe matches Discord user tokens. The first segment is a base64-encoded
// user ID, the second is a timestamp, and the third is the HMAC.
var tokenRe = regexp.MustCompile(`^(?:mfa\.[A-Za-z0-9_-]{80,120}|[A-Za-z0-9_-]{20,30}\.[A-Za-z0-9_-]{6}\.[A-Za-z0-9_-]{25,50})$`)

// LooksLikeToken reports whether s has the shape of a Discord user token.
func LooksLikeToken(s string) bool {
	return tokenRe.MatchString(s)
}

// decodeLevelDBValue decodes a Chromium Local Storage value.
//
// Chromium prefixes values with one byte: 0 means UTF-16LE, 1 means UTF-8
// (historically Latin-1). Values may be JSON-quoted.
func decodeLevelDBValue(v []byte) string {
	if len(v) == 0 {
		return ""
	}
	var s string
	switch v[0] {
	case 0:
		b := v[1:]
		if len(b)%2 == 1 {
			b = b[:len(b)-1]
		}
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		}
		s = string(utf16.Decode(u))
	case 1:
		s = string(v[1:])
	default:
		s = string(v)
	}
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var out string
		if err := json.Unmarshal([]byte(s), &out); err == nil {
			s = out
		} else {
			s = s[1 : len(s)-1]
		}
	}
	return s
}

// parseTokenValues extracts one or more user tokens from a Local Storage
// value. Older clients store a single token under "token"; newer clients keep
// a JSON object of user ID -> token under "tokens".
func parseTokenValues(s string) []string {
	s = strings.TrimSpace(s)
	if LooksLikeToken(s) {
		return []string{s}
	}
	if strings.HasPrefix(s, "{") {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(s), &m); err == nil {
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			var out []string
			for _, k := range keys {
				var tok string
				if err := json.Unmarshal(m[k], &tok); err == nil && LooksLikeToken(tok) {
					out = append(out, tok)
					continue
				}
				var nested struct {
					Token string `json:"token"`
				}
				if err := json.Unmarshal(m[k], &nested); err == nil && LooksLikeToken(nested.Token) {
					out = append(out, nested.Token)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	if strings.HasPrefix(s, "[") {
		var arr []string
		if err := json.Unmarshal([]byte(s), &arr); err == nil {
			var out []string
			for _, tok := range arr {
				if LooksLikeToken(tok) {
					out = append(out, tok)
				}
			}
			return out
		}
	}
	return nil
}

// User is the subset of the Discord user object dcord displays.
type User struct {
	ID            string `json:"id"`
	Username      string `json:"username"`
	GlobalName    string `json:"global_name"`
	Discriminator string `json:"discriminator"`
}

// DisplayName returns the name to show in the UI.
func (u *User) DisplayName() string {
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

// Handle returns @username.
func (u *User) Handle() string {
	if u == nil {
		return "@unknown"
	}
	return "@" + u.Username
}
