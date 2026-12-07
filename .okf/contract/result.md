---
type: Schema
title: Check result
description: The JSON object of one check, field by field, with status and method values.
tags: [contract, schema]
sources:
  - id: result
    resource: /check/result.go
    title: check/result.go
  - id: test
    resource: /check/check_test.go
    title: TestResultJSONOrder, TestInvalid
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# Fields (in this order)

`domain`, `status`, `method`, `available`, `tld`, `unicode_domain`, `registrar`, `registrant`, `nameservers`, `status_codes`, `created`, `updated`, `expires`, `rdap_url`, `whois_server`, `message`, `error`, `checked_at`, and `raw` only when asked for (`null` if there is none).[^result]

* `status`: available, registered, unknown, invalid, unsupported, error. `available` is true, false or null.
* `method`: rdap, whois, none (invalid input).
* RDAP answers give `rdap_url` and `whois_server` as strings, `""` when the registry has none; WHOIS and invalid answers give null. Lists are never null.
* Dates from RDAP: ISO 8601 with `+hh:mm` (UTC when the registry gave no zone), microseconds only when not zero. Dates from WHOIS: the registry's text.
* `checked_at`: when the answer was made (UTC, microseconds); a cached answer keeps its time.
* `raw`: for RDAP a summary of the registration data (handle, events, entities by role, nameservers, status, dnssec); for WHOIS `{"whois_text": ...}` (first 8000 characters).

The JSON order and null rules are checked by tests.[^test]

[^result]: check/result.go
[^test]: check/check_test.go
