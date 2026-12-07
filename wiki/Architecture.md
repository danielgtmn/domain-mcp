# Architecture

## Overview

```
MCP client (Claude, Cursor, …)
        │  stdio, streamable HTTP or SSE
        ▼
┌───────────────────────┐
│  domain-mcp           │  cmd/domain-mcp + internal/server
│  MCP tools, landing   │  (landing page, /info, /api/check, /health)
└──────────┬────────────┘
           │
           ▼
┌───────────────────────┐
│  package check        │  normalize → cache → RDAP → WHOIS
└──────────┬────────────┘
           │
      ┌────┴────┐
      ▼         ▼
   RDAP      WHOIS :43
  (HTTPS)   (IANA + registry)
```

## Components

| Path | Role |
|------|------|
| `check/` | The checks as an importable Go package: `Normalize`, `Checker` (`Check`, `CheckMany`, `SupportedTLDs`), `Result` |
| `check/normalize.go` | Validation, URL stripping, international names (IDNA 2008) |
| `check/rdap.go`, `check/bootstrap.go` | RDAP queries, the IANA service list and the built-in additions |
| `check/whois.go` | Minimal WHOIS client and free/taken patterns |
| `internal/server/` | MCP tools, HTTP routes, configuration from the environment, API key and Host/Origin checks |
| `cmd/domain-mcp/` | The binary |
| `internal/gentlds/` | Writes the [Supported TLDs](Supported-TLDs) page |

The `check` package has no MCP dependency, so other Go programs can use it directly.

## RDAP

- Service list: IANA `dns.json`, fetched on first use and again after 24 hours, plus built-in additions for TLDs IANA does not list (e.g. `.de`, `.io`, `.ch`). Only HTTPS services are used.
- If the registry links to the registrar's RDAP service, that answer is laid over the registry's (registrar name, contacts).
- HTTP 404 → **available**; 429 → rate limited; other failures → **error** (then WHOIS is tried).

## WHOIS fallback

1. Query `whois.iana.org` for the TLD → `whois:` server
2. Query registry WHOIS for the domain
3. Optional one-hop referral (thin registries)
4. Text patterns for free vs registered

WHOIS is used when the TLD has no RDAP service, or when RDAP fails and WHOIS gives a clear answer.

## Caching

- In memory, per process: **5 minutes**, at most **2048** names
- Errors and invalid inputs are not cached
- `clear_domain_cache` empties it

## Concurrency

`check_domains` checks up to 8 names at a time. Prefer modest batch sizes to avoid registry rate limits.

## Security notes

- No secrets in the default setup; the optional API key only guards the HTTP endpoint
- The MCP endpoint checks Host and Origin against an allowlist (DNS rebinding protection)
- Runs as non-root in the official Docker image
- Answers from registries are size-limited
