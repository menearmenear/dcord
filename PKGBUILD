# Maintainer: menear <menearmenear@users.noreply.github.com>
pkgname=dcord
pkgver=0.1.0
pkgrel=1
pkgdesc="Terminal Discord client for channels, mentions, and messages"
arch=('x86_64' 'aarch64')
url="https://github.com/menearmenear/dcord"
license=('MIT')
depends=()
makedepends=('go' 'git')
provides=('menear.dcord')
conflicts=('menear.dcord')
replaces=('menear.dcord')
source=("$pkgname::git+file://${startdir}")
sha256sums=('SKIP')

build() {
  cd "$srcdir/$pkgname"
  export CGO_ENABLED=0
  export GOFLAGS="-mod=vendor -trimpath"
  go build -buildvcs=false \
    -ldflags "-s -w -X dcord/internal/app.Version=${pkgver}" \
    -o dcord .
}

package() {
  install -Dm755 "$srcdir/$pkgname/dcord" "$pkgdir/usr/bin/dcord"
  install -Dm644 "$srcdir/$pkgname/LICENSE" "$pkgdir/usr/share/licenses/$pkgname/LICENSE"
}
