---
type: API
title: HTTP routes and settings
description: Routes of the HTTP transport, the access checks on /mcp, and the environment variables with their defaults.
tags: [contract, http, configuration]
sources:
  - id: http
    resource: /internal/server/http.go
    title: internal/server/http.go
  - id: config
    resource: /internal/server/config.go
    title: internal/server/config.go
  - id: wiki
    resource: /wiki/Configuration.md
    title: wiki/Configuration.md
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# Routes

| Route | Answer |
|---|---|
| `MCP_PATH` (`/mcp`) | MCP over streamable HTTP (stateless by default) |
| `GET /` | landing page for `Accept: text/html`, else the `/info` JSON |
| `GET /info` | name, version, transport, mcp_endpoint, docs, site, url |
| `GET /api/check?domain=` | one result (no raw); 400 `missing_domain` without a name |
| `GET /assets/...` | logo and fonts from the embedded `web/`; JSON 404 otherwise |
| `GET /health`, `/healthz` | `{"status":"ok"}` |

With `MCP_TRANSPORT=sse` the MCP stream is at `/sse` and clients post to the address it names (the Python version used `/messages/`).[^http]

# Access checks

* API key (`DOMAIN_MCP_API_KEY` or `MCP_API_KEY`): `Authorization: Bearer` or `X-API-Key` everywhere except `/`, `/health`, `/healthz`, `/ready`, `/info`, `/api/check`, `/assets/`; 401 JSON otherwise.
* On the MCP endpoint: POST must be JSON (400), Host must be allowed (421), a present Origin must be allowed (403). Allowed: the public host (any port), `MCP_ALLOWED_HOSTS`, `domain-mcp.gietmanic.com`, localhost and 127.0.0.1. `MCP_DISABLE_DNS_REBINDING_PROTECTION` turns Host and Origin checks off.

# Settings

`MCP_TRANSPORT` (stdio), `MCP_HOST`/`HOST` (127.0.0.1), `MCP_PORT`/`PORT` (8000), `MCP_PATH` (/mcp), `MCP_PUBLIC_HOST` (domain.mcp.danielgtmn.com), `MCP_STATELESS_HTTP` (true), `MCP_ALLOWED_HOSTS`, `MCP_ALLOWED_ORIGINS`. Empty values count as unset.[^config] The Docker image sets streamable HTTP on 0.0.0.0:8000.

[^http]: internal/server/http.go
[^config]: internal/server/config.go
