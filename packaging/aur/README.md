# Publishing dcord to the AUR

This directory contains the AUR-ready `PKGBUILD`. It builds from the GitHub
tag `v$pkgver`, so the public repository must exist before submitting.

## 1. Publish the source

```bash
cd ~/Projects/dcord
git remote add origin git@github.com:menear/dcord.git
git push -u origin master
git tag -a v0.1.0 -m "dcord 0.1.0"
git push origin v0.1.0
```

If your GitHub username or repository name differs, update `url` and `source`
in `packaging/aur/PKGBUILD`, and `url` in the main `PKGBUILD`.

## 2. Generate the AUR metadata

```bash
cd packaging/aur
makepkg --printsrcinfo > .SRCINFO
```

## 3. Push to the AUR

One-time setup: add your SSH public key at
<https://aur.archlinux.org/account/>.

```bash
cd /tmp
git clone ssh://aur@aur.archlinux.org/dcord.git
cp ~/Projects/dcord/packaging/aur/PKGBUILD /tmp/dcord/
cp ~/Projects/dcord/packaging/aur/.SRCINFO /tmp/dcord/
cd /tmp/dcord
git add PKGBUILD .SRCINFO
git commit -m "Initial import: dcord 0.1.0-1"
git push
```

## 4. Users install with one command

```bash
paru -S dcord
# or
yay -S dcord
```

For every new release, bump `pkgver`, regenerate `.SRCINFO`, and push again.
