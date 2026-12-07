---
type: Decision
title: Go rewrite with exact parity
description: The Python server was rewritten in Go to fit the OwnLabs projects; tools, results, routes and settings were kept identical and compared end to end.
tags: [decision, go, compatibility]
sources:
  - id: agents
    resource: /AGENTS.md
    title: AGENTS.md
  - id: tools
    resource: /internal/server/tools.go
    title: internal/server/tools.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# Decision

domain-mcp moved from Python (FastMCP, whoisit) to Go with the official MCP Go SDK, the same SDK and patterns as OwnMail and OwnCMS, so it can join the OwnLabs organisation. Because the hosted instance has clients, the rewrite is a drop-in replacement: the same five tools, argument defaults, result fields and messages, routes, environment variables, Docker port and health check.[^agents]

# How parity was checked

Both Docker images ran side by side and the same calls went through the MCP Inspector CLI to each: example.com (with and without raw), a random free .com, .eu and .it (WHOIS), .de (override), an international name, a pasted URL, six invalid inputs, the bulk tool, domain_info, the TLD list and the cache tool. Answers matched apart from `checked_at`.

# Kept on purpose

The WHOIS patterns with their quirks, the TLD list including IANA entries with only plain-HTTP services, the empty-list answer of `check_domains` without `truncated`.

# Changed on purpose

The `source` text of `list_supported_tlds` no longer names the Python library; the server version is the release version (FastMCP reported its own); the SSE message address; error wording for a missing argument; a failed IANA list fetch falls back to WHOIS instead of failing; registry answers are size-limited.[^tools]

[^agents]: AGENTS.md
[^tools]: internal/server/tools.go
