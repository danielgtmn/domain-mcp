# Security policy

domain-mcp runs as a public service (https://domain.mcp.danielgtmn.com), so security reports are welcome and taken seriously.

## Reporting a vulnerability

**Please do not open a public issue.** Report it privately instead:

1. Go to [Security → Report a vulnerability](https://github.com/danielgtmn/domain-mcp/security/advisories/new), or e-mail [hello@danielgtmn.com](mailto:hello@danielgtmn.com).
2. Describe what is affected, how to reproduce it (ideally a Go test or a request), and what an attacker gains. Add the version (`domain-mcp version`, or `/info`).

You get an answer within a week. Once a fix is released, the advisory is published, and you are credited unless you prefer not to be.

## Supported versions

domain-mcp is before 1.0. Only the **latest release** (and the hosted instance) receives fixes.

## Scope

In scope: this repository, for example a way around the optional API key or the Host/Origin checks of the MCP endpoint, a user making the server contact hosts other than the RDAP and WHOIS services that IANA and the registries name, reading files outside the embedded web assets, or crashes and unbounded memory use caused by input or by a malicious registry answer.

Out of scope: vulnerabilities in Go or the MCP SDK (report them upstream), the registries' RDAP and WHOIS services and the accuracy of their data, rate limiting by registries, and attackers who control the server's configuration.
