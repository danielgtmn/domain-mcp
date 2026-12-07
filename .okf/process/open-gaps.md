---
type: Process
title: Open gaps
description: Known limits and follow-ups after the Go rewrite.
tags: [process, gaps]
sources:
  - id: whois
    resource: /check/whois.go
    title: check/whois.go
  - id: rdap
    resource: /check/rdap.go
    title: check/rdap.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# Open

* WHOIS name server and registrar patterns misread some registries (.eu gives `s:`, .it gives `s` and `.cnr.it`); kept for parity, worth fixing as an announced change.[^whois]
* Registrar links and WHOIS referrals are followed wherever the registry points; there is no allowlist of hosts.[^rdap]
* Invalid international labels get the IDNA library's wording, not the Python version's (status stays `invalid`).
* No rate limit of our own on the public endpoint.

[^whois]: check/whois.go
[^rdap]: check/rdap.go
