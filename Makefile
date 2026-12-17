GO ?= go
NODE ?= node
BIN := bin/vassago
PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
DATADIR ?= $(PREFIX)/share

.PHONY: all build install test race vet smoke frontend-test clean

all: build

build:
	mkdir -p bin
	CGO_ENABLED=0 $(GO) build -buildvcs=false -trimpath -o $(BIN) ./cmd/vassago
	ln -sfn vassago bin/opticdeck
	ln -sfn vassago bin/semadesk

install: build
	install -Dm755 $(BIN) "$(DESTDIR)$(BINDIR)/vassago"
	ln -sfn vassago "$(DESTDIR)$(BINDIR)/opticdeck"
	ln -sfn vassago "$(DESTDIR)$(BINDIR)/semadesk"
	install -Dm644 SKILL.md "$(DESTDIR)$(DATADIR)/vassago/SKILL.md"
	install -Dm644 packaging/vassago.desktop "$(DESTDIR)$(DATADIR)/applications/vassago.desktop"
	install -Dm644 packaging/vassago.svg "$(DESTDIR)$(DATADIR)/icons/hicolor/scalable/apps/vassago.svg"

test:
	$(GO) test ./...

race:
	CGO_ENABLED=1 $(GO) test -race ./...

vet:
	$(GO) vet ./...

smoke: build
	./scripts/smoke.sh

frontend-test:
	$(NODE) tests/frontend.cjs

clean:
	rm -rf bin
