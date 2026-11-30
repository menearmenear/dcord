# Maintainer: menear <menear@users.noreply.github.com>
pkgname=menear.dcord
pkgver=0.1.0
pkgrel=1
pkgdesc="Terminal Discord client for channels, mentions, and messages"
arch=('x86_64' 'aarch64')
url="https://github.com/menear/dcord"
license=('MIT')
depends=()
makedepends=('go' 'git')
provides=('dcord')
conflicts=('dcord')
source=("dcord::git+file://${startdir}")
sha256sums=('SKIP')

build() {
  cd "$srcdir/dcord"
  export CGO_ENABLED=0
  export GOFLAGS="-mod=vendor -trimpath"
  go build -buildvcs=false \
    -ldflags "-s -w -X dcord/internal/app.Version=${pkgver}" \
    -o dcord .
}

package() {
  install -Dm755 "$srcdir/dcord/dcord" "$pkgdir/usr/bin/dcord"
  install -Dm644 "$srcdir/dcord/LICENSE" "$pkgdir/usr/share/licenses/$pkgname/LICENSE"
}
