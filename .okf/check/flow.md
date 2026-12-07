---
type: Concept
title: How a name is checked
description: Normalisation, cache, RDAP through the IANA list and overrides with the registrar link, then WHOIS when RDAP has no service or fails.
tags: [check, rdap, whois]
sources:
  - id: check
    resource: /check/check.go
    title: check/check.go
  - id: rdap
    resource: /check/rdap.go
    title: check/rdap.go
  - id: whois
    resource: /check/whois.go
    title: check/whois.go
  - id: normalize
    resource: /check/normalize.go
    title: check/normalize.go
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# Steps

1. **Input**: trimmed and lowercased; a pasted URL loses scheme, user, port, path, query and fragment; at least two labels; IDNA 2008 for international labels. Failures answer `invalid` with the reason; the ASCII-label messages are the earlier version's word for word.[^normalize]
2. **Cache**: 5 minutes, 2048 names, keyed by the ASCII name; errors and invalid input are not stored.[^check]
3. **RDAP**: the service comes from the overrides, then the IANA list (HTTPS entries only; fetched on first use, again after 24 h, the old list kept if a refresh fails). 404 means available. If the answer links to a registrar's RDAP service (`related`/`registration`, not HTML), that answer is laid over the registry's: objects merged, events by action, notices and remarks by title.[^rdap]
4. **WHOIS** when RDAP has no service (its answer always wins) or failed (it wins only when clear): ask whois.iana.org for the TLD's server, ask that server, follow one referral, read the text with the earlier version's patterns.[^whois]

If the IANA list cannot be fetched, RDAP counts as failed and WHOIS is tried (the Python version failed the call).

[^check]: check/check.go
[^rdap]: check/rdap.go
[^whois]: check/whois.go
[^normalize]: check/normalize.go
