# SPDX-FileCopyrightText: 2026 ani-web contributors
# SPDX-License-Identifier: GPL-3.0-or-later

NAME        := ani-web
VERSION     ?= 0.3.0
GO          ?= go
GOFLAGS     ?=
GO_LDFLAGS  ?= -X main.version=$(VERSION)

PREFIX      ?= /usr/local
EXEC_PREFIX ?= $(PREFIX)
BINDIR      ?= $(EXEC_PREFIX)/bin
DATAROOTDIR ?= $(PREFIX)/share
DATADIR     ?= $(DATAROOTDIR)
MANDIR      ?= $(DATAROOTDIR)/man
MAN1DIR     ?= $(MANDIR)/man1
DOCDIR      ?= $(DATAROOTDIR)/doc/$(NAME)

INSTALL     ?= install

SRCS        := $(shell find cmd internal web -type f \( -name '*.go' -o -name '*.html' -o -name '*.css' -o -name '*.js' \)) go.mod

.PHONY: all build check test test-js test-e2e bench install install-strip uninstall clean distclean help

all build: $(NAME)

$(NAME): $(SRCS)
	CGO_ENABLED=$${CGO_ENABLED:-0} $(GO) build $(GOFLAGS) -trimpath -ldflags "$(GO_LDFLAGS)" -o $@ ./cmd/$(NAME)

test-js:
	for f in web/app.js web/player.js web/anilist-client.js web/aniskip-client.js web/sw.js web/pow-worker.js; do node --check "$$f" || exit 1; done
	node --test tests/js/*.test.mjs

check test: test-js
	$(GO) vet ./...
	$(GO) test -race ./...

test-e2e:
	python3 tests/e2e/test_web_standards.py

bench:
	$(GO) test -run=^$$ -bench=. -benchmem ./internal/server
	$(GO) test -fuzz=FuzzRewriteM3U8 -fuzztime=5s ./internal/server
	$(GO) test -fuzz=FuzzNormalizeSubtitleToVTT -fuzztime=5s ./internal/server

install: all
	$(INSTALL) -Dm755 $(NAME) $(DESTDIR)$(BINDIR)/$(NAME)
	$(INSTALL) -Dm644 man/$(NAME).1 $(DESTDIR)$(MAN1DIR)/$(NAME).1
	$(INSTALL) -Dm644 README.md $(DESTDIR)$(DOCDIR)/README.md
	$(INSTALL) -Dm644 COPYING $(DESTDIR)$(DOCDIR)/COPYING

install-strip: all
	$(INSTALL) -Dm755 -s $(NAME) $(DESTDIR)$(BINDIR)/$(NAME)
	$(INSTALL) -Dm644 man/$(NAME).1 $(DESTDIR)$(MAN1DIR)/$(NAME).1
	$(INSTALL) -Dm644 README.md $(DESTDIR)$(DOCDIR)/README.md
	$(INSTALL) -Dm644 COPYING $(DESTDIR)$(DOCDIR)/COPYING

uninstall:
	rm -f $(DESTDIR)$(BINDIR)/$(NAME)
	rm -f $(DESTDIR)$(MAN1DIR)/$(NAME).1
	rm -rf $(DESTDIR)$(DOCDIR)

clean:
	rm -f $(NAME)

distclean: clean

help:
	@printf 'Targets: all, build, check, test, install, install-strip, uninstall, clean, distclean\n'

.PHONY: frontend
frontend:
	cd frontend && npm install && npm run build
