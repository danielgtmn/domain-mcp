---
type: Service Overview
title: domain-mcp
description: MCP server that checks domain availability, RDAP first with WHOIS fallback; hosted publicly and usable over stdio; the checks are a Go package.
tags: [overview, mcp, domains, go]
resource: https://github.com/danielgtmn/domain-mcp
status: draft
sources:
  - id: readme
    resource: /README.md
    title: README.md
  - id: agents
    resource: /AGENTS.md
    title: AGENTS.md
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# What it is

Five MCP tools (see [tools](/contract/tools.md)) that tell whether a domain is available, registered, or why that could not be decided, plus a browser landing page with a lookup form.[^readme] The hosted instance runs at `https://domain.mcp.danielgtmn.com/mcp` from the Docker image of this repository ([deployment](/process/deployment.md)).

The checks live in the Go package `check`, which has no MCP code, so other programs can use them ([why](/decisions/check-as-package.md)). `internal/server` is a thin MCP and HTTP layer on top.[^agents]

# History

The first version was Python (FastMCP, whoisit). It was rewritten in Go as a drop-in replacement: same tools, results, routes, settings and port ([why and how parity was checked](/decisions/go-rewrite-parity.md)).

# Layout

| Path | Contents |
|---|---|
| `check/` | input, RDAP, WHOIS, cache, `Result` |
| `internal/server/` | tools, HTTP routes, landing page assets, settings |
| `cmd/domain-mcp/` | the binary |
| `wiki/` | user documentation (synced to the GitHub wiki) |

[^readme]: README.md
[^agents]: AGENTS.md
