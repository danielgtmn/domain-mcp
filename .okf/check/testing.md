---
type: Process
title: Testing
description: Unit tests against fake registries, live tests behind a build tag, a fuzz target, and the end-to-end check with a real MCP client.
tags: [testing]
sources:
  - id: checktest
    resource: /check/check_test.go
    title: check/check_test.go
  - id: live
    resource: /check/live_test.go
    title: check/live_test.go
  - id: servertest
    resource: /internal/server/server_test.go
    title: internal/server/server_test.go
  - id: agents
    resource: /AGENTS.md
    title: AGENTS.md
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# Layers

* `make test`: RDAP against an `httptest` TLS fake (bootstrap, registry with registrar link, 404, 429, 502, wrong object class), WHOIS against an in-memory dialer; server tests for routes, API key, Host/Origin checks and the tools over an in-memory MCP connection. No network.[^checktest][^servertest]
* `make live`: the Python version's network tests (google.com, a free .com, denic.de, a bulk check, the cache) plus a WHOIS fallback for .eu.[^live]
* `make fuzz`: `FuzzNormalize`.
* End to end before calling a change done: the Docker image, a real MCP client, real domains, the landing page.[^agents]

[^checktest]: check/check_test.go
[^servertest]: internal/server/server_test.go
[^live]: check/live_test.go
[^agents]: AGENTS.md
