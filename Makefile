BINARY  ?= dcord
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  = -s -w -X dcord/internal/app.Version=$(VERSION)
GOFLAGS  = -mod=vendor -trimpath
PREFIX  ?= $(HOME)/.local

.PHONY: build test vet install uninstall package repo serve-repo clean

build:
	CGO_ENABLED=0 GOFLAGS="$(GOFLAGS)" go build -buildvcs=false -ldflags "$(LDFLAGS)" -o $(BINARY) .

test:
	go test ./...

vet:
	go vet ./...

install: build
	install -Dm755 $(BINARY) $(DESTDIR)$(PREFIX)/bin/$(BINARY)

uninstall:
	rm -f $(DESTDIR)$(PREFIX)/bin/$(BINARY)

package:
	makepkg -f

repo: package
	mkdir -p repo
	cp -f dcord-[0-9]*.pkg.tar.zst repo/
	repo-add -R repo/dcord.db.tar.gz repo/dcord-[0-9]*.pkg.tar.zst
	cp -f repo/dcord-[0-9]*.pkg.tar.zst repo/dcord-$$(uname -m).pkg.tar.zst

serve-repo:
	cd repo && python3 -m http.server 8080

clean:
	rm -f $(BINARY) *.pkg.tar.* *.tar.gz *.tar.xz *.tar.zst
	rm -rf pkg src repo
