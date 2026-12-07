# Installation

Two ways to use domain-mcp:

1. **Hosted remote MCP** (no install) — [https://domain.mcp.danielgtmn.com/mcp](https://domain.mcp.danielgtmn.com/mcp)
2. **Local / self-hosted** — Go, Docker, or your own deploy

For full client-by-client remote setup (Cursor, Claude Desktop, VS Code, Windsurf, …), see the [README § Install remote MCP](https://github.com/danielgtmn/domain-mcp#install-remote-mcp-hosted) or [Configuration](Configuration).

## Hosted (recommended)

```text
https://domain.mcp.danielgtmn.com/mcp
```

Health: https://domain.mcp.danielgtmn.com/health

Minimal config (clients with native HTTP MCP):

```json
{
  "mcpServers": {
    "domain-mcp": {
      "url": "https://domain.mcp.danielgtmn.com/mcp"
    }
  }
}
```

Stdio-only clients (Claude Desktop, etc.):

```json
{
  "mcpServers": {
    "domain-mcp": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "https://domain.mcp.danielgtmn.com/mcp"]
    }
  }
}
```

Claude Code:

```bash
claude mcp add --transport http domain-mcp https://domain.mcp.danielgtmn.com/mcp
```

## Requirements (local)

- [Go](https://go.dev/dl/) (the version in `go.mod`) to build from source, or Docker
- Network access to public RDAP (HTTPS) and WHOIS (TCP port 43) servers
- Optional: Node 18+ (for `mcp-remote`)

## From source

```bash
git clone https://github.com/danielgtmn/domain-mcp.git
cd domain-mcp
make build          # bin/domain-mcp
./bin/domain-mcp    # stdio; MCP_TRANSPORT=streamable-http for HTTP
```

Or install the binary into your Go bin directory:

```bash
go install github.com/danielgtmn/domain-mcp/cmd/domain-mcp@latest
domain-mcp
```

## Docker

HTTP (default):

```bash
docker pull ghcr.io/danielgtmn/domain-mcp:latest
docker run --rm -p 8000:8000 ghcr.io/danielgtmn/domain-mcp:latest
# http://localhost:8000/mcp
```

stdio:

```bash
docker run -i --rm -e MCP_TRANSPORT=stdio ghcr.io/danielgtmn/domain-mcp:latest
```

See [Docker](Docker) for tags and Coolify hosting.

## Verify

Hosted:

```bash
curl -sS https://domain.mcp.danielgtmn.com/health
```

Local server (HTTP):

```bash
MCP_TRANSPORT=streamable-http ./bin/domain-mcp &
curl -sS 'http://localhost:8000/api/check?domain=example.com'
```

You should see `"status":"registered"` for `example.com`.

## As a Go package

The checks are an importable package, usable without the MCP server:

```go
import "github.com/danielgtmn/domain-mcp/check"

c := check.New(check.Config{})
r := c.Check(ctx, "example.com", check.Options{})
fmt.Println(r.Status) // registered
```
