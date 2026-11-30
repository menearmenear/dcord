package auth

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
)

// Candidate is a LevelDB directory that may contain a Discord token.
type Candidate struct {
	Path  string
	Label string
}

// Source is a token found in a local app/browser data directory.
type Source struct {
	Token     string
	Candidate Candidate
}

type candidateSpec struct {
	path  string
	label string
}

// Candidates returns all known Discord/Chromium LevelDB stores that exist.
func Candidates() []Candidate {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	expand := func(p string) string {
		if strings.HasPrefix(p, "~/") {
			return filepath.Join(home, p[2:])
		}
		return p
	}

	var specs []candidateSpec
	add := func(path, label string) {
		specs = append(specs, candidateSpec{expand(path), label})
	}
	addGlob := func(pattern, label string) {
		matches, _ := filepath.Glob(expand(pattern))
		sort.Strings(matches)
		for _, m := range matches {
			base := expand(pattern[:strings.Index(pattern, "*")])
			rel, err := filepath.Rel(base, m)
			profile := ""
			if err == nil && rel != "." {
				profile = strings.Split(rel, string(os.PathSeparator))[0]
			}
			l := label
			if profile != "" {
				l += " (" + profile + ")"
			}
			add(m, l)
		}
	}

	// Discord desktop clients.
	for _, d := range []struct{ dir, label string }{
		{"~/.config/discord", "Discord"},
		{"~/.config/discordcanary", "Discord Canary"},
		{"~/.config/discordptb", "Discord PTB"},
		{"~/.config/discorddevelopment", "Discord Development"},
		{"~/.var/app/com.discordapp.Discord/config/discord", "Discord (Flatpak)"},
		{"~/.var/app/com.discordapp.DiscordCanary/config/discordcanary", "Discord Canary (Flatpak)"},
		{"~/.var/app/com.discordapp.DiscordPTB/config/discordptb", "Discord PTB (Flatpak)"},
		{"~/snap/discord/current/.config/discord", "Discord (Snap)"},
	} {
		add(d.dir+"/Local Storage/leveldb", d.label)
	}

	// Electron Discord clients. Some keep the web session in sessionData,
	// others use the normal userData layout.
	for _, d := range []struct{ dir, label string }{
		{"~/.config/vesktop", "Vesktop"},
		{"~/.config/Vesktop", "Vesktop"},
		{"~/.config/legcord", "Legcord"},
		{"~/.config/Legcord", "Legcord"},
		{"~/.config/equibop", "Equibop"},
		{"~/.config/Equibop", "Equibop"},
		{"~/.config/webcord", "WebCord"},
		{"~/.config/WebCord", "WebCord"},
		{"~/.config/armcord", "ArmCord"},
		{"~/.config/ArmCord", "ArmCord"},
		{"~/.config/dorion", "Dorion"},
	} {
		add(d.dir+"/sessionData/Local Storage/leveldb", d.label)
		add(d.dir+"/Local Storage/leveldb", d.label)
		add(d.dir+"/sessionData", d.label)
	}

	// Chromium-based browsers.
	for _, b := range []struct{ base, label string }{
		{"~/.config/google-chrome", "Chrome"},
		{"~/.config/chromium", "Chromium"},
		{"~/.config/BraveSoftware/Brave-Browser", "Brave"},
		{"~/.config/microsoft-edge", "Edge"},
		{"~/.config/vivaldi", "Vivaldi"},
		{"~/.config/opera", "Opera"},
		{"~/.config/thorium", "Thorium"},
		{"~/.config/yandex-browser", "Yandex Browser"},
		{"~/.config/ungoogled-chromium", "ungoogled-chromium"},
		{"~/.var/app/com.google.Chrome/config/google-chrome", "Chrome (Flatpak)"},
		{"~/.var/app/org.chromium.Chromium/config/chromium", "Chromium (Flatpak)"},
		{"~/.var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser", "Brave (Flatpak)"},
		{"~/.var/app/com.microsoft.Edge/config/microsoft-edge", "Edge (Flatpak)"},
		{"~/.var/app/com.vivaldi.Vivaldi/config/vivaldi", "Vivaldi (Flatpak)"},
	} {
		add(b.base+"/Local Storage/leveldb", b.label)
		addGlob(b.base+"/*/Local Storage/leveldb", b.label)
	}

	seen := map[string]bool{}
	var out []Candidate
	for _, s := range specs {
		abs, err := filepath.Abs(s.path)
		if err != nil {
			continue
		}
		if seen[abs] || !isLevelDBDir(abs) {
			continue
		}
		seen[abs] = true
		out = append(out, Candidate{Path: abs, Label: s.label})
	}
	return out
}

func isLevelDBDir(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, "CURRENT"))
	return err == nil && !st.IsDir()
}

// ReadTokens returns all Discord-shaped tokens stored in one LevelDB.
func ReadTokens(c Candidate) ([]string, error) {
	tmp, err := copyLevelDB(c.Path)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	db, err := leveldb.OpenFile(tmp, &opt.Options{ReadOnly: true, ErrorIfMissing: true})
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", c.Label, err)
	}
	defer db.Close()

	var tokens []string
	seen := map[string]bool{}
	it := db.NewIterator(nil, nil)
	defer it.Release()
	for it.Next() {
		k := string(it.Key())
		if !strings.HasSuffix(k, "token") && !strings.HasSuffix(k, "tokens") {
			continue
		}
		// Only consider keys belonging to Discord. Chromium keys look like
		// _https://discord.com\x00\x01token.
		if !strings.Contains(k, "discord.com") && !strings.Contains(k, "discordapp.com") &&
			k != "token" && !strings.HasSuffix(k, "\x01token") && !strings.HasSuffix(k, "\x00token") {
			continue
		}
		v := append([]byte(nil), it.Value()...)
		for _, tok := range parseTokenValues(decodeLevelDBValue(v)) {
			if seen[tok] {
				continue
			}
			seen[tok] = true
			tokens = append(tokens, tok)
		}
	}
	if err := it.Error(); err != nil {
		return nil, fmt.Errorf("read %s: %w", c.Label, err)
	}
	return tokens, nil
}

func copyLevelDB(src string) (string, error) {
	tmp, err := os.MkdirTemp("", "dcord-leveldb-*")
	if err != nil {
		return "", err
	}
	cleanup := func() { os.RemoveAll(tmp) }

	entries, err := os.ReadDir(src)
	if err != nil {
		cleanup()
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if name == "LOCK" || name == "LOG" || name == "LOG.old" {
			continue
		}
		in, err := os.Open(filepath.Join(src, name))
		if err != nil {
			cleanup()
			return "", err
		}
		out, err := os.OpenFile(filepath.Join(tmp, name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			in.Close()
			cleanup()
			return "", err
		}
		_, err = io.Copy(out, in)
		in.Close()
		out.Close()
		if err != nil {
			cleanup()
			return "", err
		}
	}
	if _, err := os.Stat(filepath.Join(tmp, "CURRENT")); err != nil {
		cleanup()
		return "", fmt.Errorf("not a leveldb directory: %s", src)
	}
	return tmp, nil
}

// CollectTokens scans every candidate and returns unique tokens with their
// source. Scanning errors are returned separately so one bad browser profile
// does not hide the rest.
func CollectTokens() ([]Source, []error) {
	var out []Source
	var errs []error
	seen := map[string]bool{}
	for _, c := range Candidates() {
		toks, err := ReadTokens(c)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, t := range toks {
			if seen[t] {
				continue
			}
			seen[t] = true
			out = append(out, Source{Token: t, Candidate: c})
		}
	}
	return out, errs
}
