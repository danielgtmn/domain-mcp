# domain-mcp Wiki

**domain-mcp** is an open-source [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) server that checks whether domain names are **available to register** or **already taken**.

It uses **RDAP** first (structured JSON from registries) and falls back to **WHOIS** when a TLD has no RDAP endpoint.

**Hosted endpoint:** [https://domain.mcp.danielgtmn.com/mcp](https://domain.mcp.danielgtmn.com/mcp)

Open [https://domain.mcp.danielgtmn.com/](https://domain.mcp.danielgtmn.com/) in a browser for the landing page (lookup + copy the MCP URL). JSON stays at `/info`.

> Documentation in this wiki is generated from the [`wiki/`](https://github.com/danielgtmn/domain-mcp/tree/main/wiki) folder in the repository. Prefer pull requests there over editing the wiki UI.

## Quick links

| Page | Description |
|------|-------------|
| [Installation](Installation) | Install from source, Docker, or as a Go package |
| [Configuration](Configuration) | MCP client configs (Claude, Cursor, Docker) |
| [Tools](Tools) | MCP tools, parameters, and response fields |
| [Supported TLDs](Supported-TLDs) | Full table of **1,200+** RDAP TLDs + WHOIS notes |
| [Architecture](Architecture) | How checks work under the hood |
| [Docker](Docker) | Images, tags, and release pipeline |
| [FAQ](FAQ) | Common questions and caveats |

## Project

- **Repository:** https://github.com/danielgtmn/domain-mcp
- **License:** MIT
- **Issues:** https://github.com/danielgtmn/domain-mcp/issues

## Disclaimer

“Available” means **no registration record was found** via RDAP/WHOIS. It is **not** a purchase guarantee. Premium, reserved, or policy-blocked names may still be unregistrable. Always confirm at a registrar before buying.
