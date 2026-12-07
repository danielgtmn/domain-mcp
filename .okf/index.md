---
okf_version: "0.2"
---

# domain-mcp knowledge bundle

Knowledge about domain-mcp (`github.com/danielgtmn/domain-mcp`): an MCP server that checks whether domain names are available or registered (RDAP first, WHOIS fallback), hosted at https://domain.mcp.danielgtmn.com. Built from the code, `wiki/`, AGENTS.md and the Python-to-Go rewrite that preserved the earlier version's contract.

* [Overview](overview.md) - What domain-mcp is, how it is deployed, and how the repository is laid out

# Sections

* [Contract](contract/) - What clients rely on: tools, result fields, HTTP routes, settings
* [Checks](check/) - How a name is checked: input, RDAP, WHOIS, cache
* [Decisions](decisions/) - Durable "why we do it this way" decisions
* [Process](process/) - Tests, pull requests, releases, deployment, open gaps
