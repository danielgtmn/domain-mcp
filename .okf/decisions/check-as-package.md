---
type: Decision
title: The checks as a package
description: Domain checks live in check/, an importable package without MCP code, kept in this repository for now.
tags: [decision, architecture]
sources:
  - id: check
    resource: /check/check.go
    title: check/check.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# Decision

The checks are useful outside MCP (for example next to the DNS provider library of OwnLabs, for an app that wants to know whether a name is free before setting records). They are the package `github.com/danielgtmn/domain-mcp/check` with a small API (`New`, `Check`, `CheckMany`, `SupportedTLDs`, `Normalize`, `Result`) and no MCP or HTTP-server code.[^check]

They stay in this repository until a second user exists: a separate module now would mean two release cycles for one program. Moving out later is a copy of `check/` and an import path change.

[^check]: check/check.go
