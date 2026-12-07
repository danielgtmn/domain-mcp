---
type: API
title: MCP tools
description: check_domain, check_domains, domain_info, list_supported_tlds and clear_domain_cache, with arguments, defaults and answer shapes.
tags: [contract, mcp, tools]
sources:
  - id: tools
    resource: /internal/server/tools.go
    title: internal/server/tools.go
  - id: wiki
    resource: /wiki/Tools.md
    title: wiki/Tools.md
  - id: tests
    resource: /internal/server/server_test.go
    title: TestToolsContract
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# Tools

| Tool | Arguments (default) | Answer |
|---|---|---|
| `check_domain` | `domain` (required), `include_raw` (false), `use_cache` (true) | one [result](/contract/result.md) |
| `check_domains` | `domains` (required list), `include_raw`, `use_cache` | `count`, `truncated`, `available`, `registered`, `other`, `results` in input order; at most 50 names; an empty list answers without `truncated` |
| `domain_info` | `domain`, `include_raw` | a result, plus `note` when the name looks free; always uses the cache |
| `list_supported_tlds` | none | `count`, `source`, `whois_fallback`, `wiki`, `tlds` (IANA file, plain-HTTP entries included, plus overrides) |
| `clear_domain_cache` | none | `{"status":"ok","message":"Domain check cache cleared"}` |

Every answer is a JSON object: structured content, and the same object as indented JSON text (output schema: any object).[^tools] Defaults are in the input schema, so clients see them. Schema checks are verified by a test.[^tests]

A missing required argument is a tool error (`isError`); its wording differs from the Python version.

[^tools]: internal/server/tools.go
[^tests]: internal/server/server_test.go
