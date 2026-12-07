---
type: Runbook
title: Deployment
description: The hosted instance runs the Docker image on Coolify behind a proxy; how to roll out and roll back.
tags: [deployment, coolify, docker]
sources:
  - id: docker
    resource: /wiki/Docker.md
    title: wiki/Docker.md
  - id: dockerfile
    resource: /Dockerfile
    title: Dockerfile
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# Setup

Coolify runs the image as streamable HTTP on port 8000 at `/mcp`, public host `domain.mcp.danielgtmn.com` (alias `domain-mcp.gietmanic.com`). The image sets the transport, bind address, port, path, public host and stateless mode itself, runs as user 1000, and has `curl` for Coolify's health check on `/health`.[^dockerfile][^docker]

# Roll out

Build from the release tag (or the Dockerfile in the repository), deploy, then check `/health`, `/info` (version), the landing page, and one `tools/list` and `check_domain` call with an MCP client. Settings in Coolify stay as they are; no new variables are needed.

# Roll back

Deploy the previous image tag (the last Python release) — nothing is stored, so there is no data to migrate either way.

[^dockerfile]: Dockerfile
[^docker]: wiki/Docker.md
