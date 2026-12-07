# Configuration

domain-mcp supports two modes:

| Mode | When | Endpoint |
|------|------|----------|
| **stdio** (default locally) | Local clients, `domain-mcp` binary | process stdin/stdout |
| **streamable-http** | Hosted / Docker / Coolify | `https://…/mcp` |

## Hosted instance

```text
https://domain.mcp.danielgtmn.com/mcp
```

| Check | URL |
|-------|-----|
| MCP | https://domain.mcp.danielgtmn.com/mcp |
| Health | https://domain.mcp.danielgtmn.com/health |
| Landing (browser) | https://domain.mcp.danielgtmn.com/ |
| Info (JSON) | https://domain.mcp.danielgtmn.com/info |

### Install on every major client

Copy-paste configs for **Cursor, Claude Desktop, Claude Code, VS Code, Windsurf, Cline/Roo, Continue, Zed, JetBrains**, plus the `mcp-remote` bridge and API-key examples, live in the project README:

→ **[README · Install remote MCP (hosted)](https://github.com/danielgtmn/domain-mcp#install-remote-mcp-hosted)**

Minimal patterns:

**Native HTTP URL**

```json
{
  "mcpServers": {
    "domain-mcp": {
      "url": "https://domain.mcp.danielgtmn.com/mcp"
    }
  }
}
```

**Stdio bridge** (Claude Desktop and other stdio-only hosts; needs Node 18+)

```json
{
  "mcpServers": {
    "domain-mcp": {
      "command": "npx",
      "args": [
        "-y",
        "mcp-remote",
        "https://domain.mcp.danielgtmn.com/mcp"
      ]
    }
  }
}
```

**Claude Code**

```bash
claude mcp add --transport http domain-mcp https://domain.mcp.danielgtmn.com/mcp
```

**Optional API key** (`DOMAIN_MCP_API_KEY` on the server)

```json
{
  "mcpServers": {
    "domain-mcp": {
      "url": "https://domain.mcp.danielgtmn.com/mcp",
      "headers": {
        "Authorization": "Bearer YOUR_API_KEY"
      }
    }
  }
}
```

## Environment variables

| Variable | Default | Description |
|----------|---------|-------------|
| `MCP_TRANSPORT` | `stdio` | `stdio` \| `streamable-http` (also `http`) \| `sse` (stream at `/sse`) |
| `MCP_HOST` / `HOST` | `127.0.0.1` | Bind address (`0.0.0.0` in Docker) |
| `MCP_PORT` / `PORT` | `8000` | HTTP port |
| `MCP_PATH` | `/mcp` | Streamable HTTP path |
| `MCP_PUBLIC_HOST` | `domain.mcp.danielgtmn.com` | Public hostname (Host allowlist + website URL). `domain-mcp.gietmanic.com` stays allowed as a legacy alias. |
| `MCP_STATELESS_HTTP` | `true` | Stateless HTTP (proxy-friendly) |
| `DOMAIN_MCP_API_KEY` / `MCP_API_KEY` | _(empty)_ | If set, require `Authorization: Bearer …` or `X-API-Key` |
| `MCP_ALLOWED_HOSTS` | _(derived)_ | Extra comma-separated Host values |
| `MCP_ALLOWED_ORIGINS` | _(derived)_ | Extra comma-separated Origin values |
| `MCP_DISABLE_DNS_REBINDING_PROTECTION` | `false` | Turn the Host/Origin checks off (not recommended) |

Docker image defaults to `MCP_TRANSPORT=streamable-http` and `MCP_HOST=0.0.0.0`.

## Local stdio

Build the binary (`make build`, or `go install github.com/danielgtmn/domain-mcp/cmd/domain-mcp@latest`) and point the client at it:

```json
{
  "mcpServers": {
    "domain-mcp": {
      "command": "/absolute/path/to/domain-mcp"
    }
  }
}
```

Ensure outbound HTTPS (RDAP) and TCP/43 (WHOIS fallback).

## Docker as MCP server

HTTP (default image mode) — point clients at `http://localhost:8000/mcp`.

stdio:

```json
{
  "mcpServers": {
    "domain-mcp": {
      "command": "docker",
      "args": [
        "run",
        "-i",
        "--rm",
        "-e",
        "MCP_TRANSPORT=stdio",
        "ghcr.io/danielgtmn/domain-mcp:latest"
      ]
    }
  }
}
```

## Cache

Successful lookups are cached **in memory for 5 minutes** per process. Restart the server or call `clear_domain_cache` to flush.

No API keys are required for RDAP/WHOIS. Optional `DOMAIN_MCP_API_KEY` only gates the public HTTP endpoint.
