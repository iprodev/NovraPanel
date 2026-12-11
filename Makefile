# SPDX-License-Identifier: AGPL-3.0-or-later

VERSION ?= dev
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)
BUILD   := CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)"

# The kinds of machine a release has the panel for.
TARGETS := linux/amd64 linux/arm64 linux/arm windows/amd64 darwin/amd64 darwin/arm64

.PHONY: all web build check go-check web-check sh-check license-check dist clean

all: web build

# The page, into web/dist, which the program embeds.
web:
	cd web && npm ci --no-audit --no-fund && npm run build

build:
	$(BUILD) -o bin/novra-panel ./cmd/novra-panel

check: go-check web-check sh-check license-check

go-check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "gofmt has something to say" >&2; exit 1; }
	go vet ./...
	go test -race ./...

web-check:
	cd web && npm run check

sh-check:
	shellcheck install.sh scripts/*.sh

license-check:
	sh scripts/check-licenses.sh

dist:
	rm -rf dist && mkdir -p dist
	@set -e; for t in $(TARGETS); do \
	  os=$${t%%/*}; arch=$${t#*/}; ext=; [ $$os = windows ] && ext=.exe; \
	  out=dist/novra-panel-$$os-$$arch$$ext; echo "$$out"; \
	  GOOS=$$os GOARCH=$$arch GOARM=7 $(BUILD) -o $$out ./cmd/novra-panel; \
	done

clean:
	rm -rf bin dist web/dist/assets web/dist/index.html web/dist/favicon.svg
