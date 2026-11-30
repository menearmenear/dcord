# dcord

A small terminal Discord client in Go. It reads server channels, shows your
mention inbox, and sends messages — all from the terminal.

> **Warning:** dcord authenticates with a Discord **user token**, which is
> against Discord's Terms of Service. Using a user-token client can get your
> account limited or banned. Use it at your own risk, and never share your
> token with anyone.

## Features

- Guild channels and direct messages in a three-pane TUI
- Mentions inbox, with unread counts from Discord's read state
- Live messages over the gateway (edits, deletes, and read-state changes)
- Message composer with multi-line input
- Plain-text CLI commands for scripting
- Automatic token discovery from installed Discord clients and Chromium-based
  browsers, with every candidate token validated before use
- Single static binary, no runtime dependencies

## Install (Arch / CachyOS)

```bash
cd ~/Projects/dcord
makepkg -f
sudo pacman -U dcord-0.1.0-1-x86_64.pkg.tar.zst
```

The package is named `dcord`, installs `/usr/bin/dcord`, and can be removed
with:

```bash
sudo pacman -Rns dcord
```

## One-command install for other people

**GitHub Releases (no repository setup).** Pacman requires a detached `.sig`
when installing from a remote URL, and refuses an unsigned remote package. The
installer script downloads the package first and installs it from the local
filesystem, which avoids that restriction:

```bash
curl -fsSL https://github.com/menearmenear/dcord/releases/latest/download/install.sh | sudo bash
```

The script is short and only downloads the latest release asset, then runs
`pacman -U`. Prefer to do it yourself? Two commands:

```bash
curl -fLO https://github.com/menearmenear/dcord/releases/latest/download/dcord-x86_64.pkg.tar.zst
sudo pacman -U ./dcord-x86_64.pkg.tar.zst
```

A direct `sudo pacman -U https://...` only works if the package is signed and
the signing key is already trusted on that machine.

**AUR.** Publish this package to the AUR, then Arch users install it with one
command through an AUR helper:

```bash
paru -S dcord
# or
yay -S dcord
```

`sudo pacman -S dcord` only works if a repository containing dcord is already
configured — pacman cannot install AUR packages directly by name.

**Custom binary repository.** `make repo` builds a pacman repository under
`repo/`. Host that directory over HTTPS, then add this to `/etc/pacman.conf`
on each machine:

```ini
[dcord]
SigLevel = Optional TrustAll
Server = https://your-domain.example/dcord
```

After that:

```bash
sudo pacman -S dcord
```

The package is named `dcord`, so removal is simply:

```bash
sudo pacman -Rns dcord
```


## First run

```bash
dcord login
```

dcord looks for a token in local Discord, Vesktop/Legcord/Equibop, and
Chromium-based browser profiles, validates each one against Discord, and saves
the first working account. Tokens are never printed.

If detection fails, log in to Discord in the browser, or pass a token directly:

```bash
dcord login --no-detect --token 'YOUR_TOKEN'
# or, avoiding shell history:
read -rs DCORD_TOKEN && export DCORD_TOKEN && dcord whoami
```

The token is stored in `~/.config/dcord/config.toml` with `0600` permissions.

## TUI

Run `dcord` with no arguments. dcord opens the mentions inbox when unread
mentions exist, otherwise it opens the first guild and channel.

| Key | Action |
| --- | --- |
| `tab` / `shift+tab` | Move between panes |
| `j` / `k` | Move or scroll |
| `enter` | Open channel, jump to mention, or start composing |
| `i` | Write a message |
| `ctrl+j` | Newline in the composer |
| `esc` | Cancel composing / leave mentions |
| `m` | Mentions inbox |
| `a` | Mark the selected channel or mention read |
| `r` | Refresh |
| `g` / `G` | Top / bottom |
| `?` | Help |
| `q` | Quit |

## CLI

```bash
dcord whoami
dcord guilds
dcord channels Hypixel
dcord mentions -n 20
dcord read 'Hypixel/#showcase' -n 30
dcord send 'Hypixel/#showcase' 'hello from the terminal'
dcord watch 'Hypixel/#showcase'
```

Channels can be specified by ID, `#name`, `Server/#name`, or a DM recipient
name. Most commands support `--json`.

## Build from source

Requires Go 1.24 or newer.

```bash
make build      # builds ./dcord
make test       # runs unit tests
make install    # installs to ~/.local/bin
```

Dependencies are vendored, so the build works offline.

## Configuration

| Path | Purpose |
| --- | --- |
| `~/.config/dcord/config.toml` | Token and account metadata (`0600`) |

Environment variables:

- `DCORD_TOKEN` — use this token instead of the saved one.
- `DCORD_CONFIG_DIR` — override the configuration directory.

## License

MIT. See [LICENSE](LICENSE). dcord is not affiliated with Discord.
