.PHONY: build test live fuzz lint okf tlds docker

VERSION ?= dev

# The binary, with the version shown on the landing page and in /info.
build:
	go build -trimpath -ldflags "-X main.version=$(VERSION)" -o bin/domain-mcp ./cmd/domain-mcp

# go vet and the tests with the race detector. RDAP and WHOIS run against
# fakes; nothing goes to the network.
test:
	go vet ./... && go test -race ./...

# The same checks against the public RDAP and WHOIS servers.
live:
	go test -tags live -run Live -v ./check/

# The input normaliser's fuzz target for a while (FUZZTIME=5m for longer).
FUZZTIME ?= 1m
fuzz:
	go test -run '^$$' -fuzz '^FuzzNormalize$$' -fuzztime $(FUZZTIME) ./check

lint:
	shellcheck scripts/*.sh && scripts/commit-type_test.sh && go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12

# The knowledge bundle in .okf/ against the OKF v0.2 rules (needs uv; the
# vendored validate skill fetches PyYAML).
okf:
	uv run .claude/skills/validate/scripts/okf_validate.py .okf --strict

# Regenerate wiki/Supported-TLDs.md from the IANA list (network).
tlds:
	go run ./internal/gentlds

docker:
	docker build --build-arg VERSION=$(VERSION) -t domain-mcp:$(VERSION) .
