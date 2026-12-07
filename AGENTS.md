# AGENTS.md

Guidance for AI coding agents (and people) working on domain-mcp. User
documentation lives in [`wiki/`](wiki/) and is copied to the GitHub wiki by
a workflow: edit it there.

## What this is

An MCP server that checks whether domain names are available or
registered: RDAP first (IANA service list plus built-in additions), WHOIS
as the fallback. It runs publicly at https://domain.mcp.danielgtmn.com
(Coolify, Docker image from this repository) and also locally over stdio.
It was rewritten from Python to Go as a drop-in replacement; it may move
to the OwnLabs organisation later.

## Layout

```
check/                 the checks as an importable package, no MCP inside:
  normalize.go         input cleaning, IDNA 2008, the validation messages
  bootstrap.go         IANA dns.json (24 h), Overrides, RIR names
  rdap.go              RDAP query, registrar link merge, answer summary (raw)
  whois.go             WHOIS client and free/taken patterns
  check.go cache.go    Checker: Check, CheckMany, SupportedTLDs; result cache
  result.go            Result and its JSON form (the contract)
internal/server/       MCP tools (tools.go), HTTP routes and landing page
                       (http.go, web/), environment settings (config.go), Run
internal/gentlds/      writes wiki/Supported-TLDs.md (make tlds)
cmd/domain-mcp/        the binary
wiki/                  documentation (synced to the GitHub wiki)
.okf/                  knowledge bundle (Open Knowledge Format)
.claude/skills/        the OKF skills (okf, validate, visualize), vendored unchanged
scripts/               commit-type.sh (Conventional Commits check) and its test
```

## Rules that are easy to break

- **The tool answers are a public contract.** Tool names, argument names
  and defaults, the JSON fields of `check.Result` (names, order, `null`
  versus `""`, `raw` only with `include_raw`), the `check_domains` summary
  (no `truncated` for an empty list), the `note` of `domain_info`, the
  messages in `message`/`error`, the HTTP routes and the environment
  variables are used by clients of the hosted instance. Change them only on
  purpose, with a test, and say so in the pull request.
- **The WHOIS patterns are kept as they were**, quirks included (the
  "Name servers:" header is read as a name server). Improving them changes
  answers; do it as a separate, announced change with tests.
- **`check` stays free of MCP and HTTP-server code** so it can move next to
  other OwnLabs libraries. The server is a thin layer on top.
- **Tests do not reach the network.** RDAP runs against an
  `httptest.NewTLSServer` fake, WHOIS against an in-memory dialer
  (`check_test.go`). Real registries only in `live_test.go` (`-tags live`).
- **Untrusted input has limits.** Registry answers are read with `maxBody`;
  the normaliser is fuzzed (`FuzzNormalize`).
- **User-facing text names effects, not libraries** (tool descriptions,
  landing page, README, wiki).
- Pin GitHub Actions to commit SHAs with a version comment. Do not copy
  code from AGPL projects (OwnMail): this repository is MIT.

## Commands

```sh
make test     # go vet + go test -race (fakes, no network)
make live     # against real registries
make fuzz     # FuzzNormalize for a minute (FUZZTIME=5m)
make lint     # shellcheck, script tests, actionlint
make okf      # validate the knowledge bundle (needs uv)
make tlds     # regenerate wiki/Supported-TLDs.md
make docker   # build the image
```

## Done means tested

Every change comes with tests. A change to the checks or the tools is
also run end to end before it is called done: build and run the Docker
image, call the tools with a real MCP client (for example
`npx @modelcontextprotocol/inspector --cli http://localhost:8000/mcp --transport http --method tools/list`)
against real domains, and load the landing page. If that was not possible,
say so explicitly.

## Git, pull requests, releases

- `main` takes pull requests. **Conventional Commits** for every commit and
  PR title (`feat:`, `fix:`, `perf:`, `docs:`, `chore:`, `ci:`,
  `refactor:`, `test:`, `build:`, optional scope and `!`); the `commits`
  check enforces it.
- Update the wiki (and README where it covers the same) and `.okf/` (its
  `generated` and `log.md`, then `make okf`) in the same PR as the
  behaviour they describe. The bundle is public: cite code, wiki, commits
  or issues, nothing internal.
- Releases: publish a GitHub Release `vX.Y.Z`; the Release Docker Image
  workflow pushes `ghcr.io/danielgtmn/domain-mcp` with that version. The
  hosted instance is then redeployed from that image.
