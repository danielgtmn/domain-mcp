---
type: Process
title: Contributing and releases
description: Pull requests with Conventional Commits; wiki, README and this bundle in the same PR; a GitHub Release builds the image.
tags: [process, git, release]
sources:
  - id: agents
    resource: /AGENTS.md
    title: AGENTS.md
  - id: contributing
    resource: /CONTRIBUTING.md
    title: CONTRIBUTING.md
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-07T08:00:00Z }
---

# Rules

* Conventional Commits for every commit and pull request title, checked by the `commits` workflow. CI jobs: `go` (format, vet, tidy, tests, fuzz), `lint` (shellcheck, actionlint), `docker` (build and smoke test).[^agents]
* Wiki, README and this bundle change with the behaviour; the Wiki workflow copies `wiki/` to the GitHub wiki on push to `main`. Validate with `make okf`.
* Releases: publish a GitHub Release `vX.Y.Z`; the Release Docker Image workflow pushes multi-arch images to `ghcr.io/danielgtmn/domain-mcp` with that version built in.[^contributing]

[^agents]: AGENTS.md
[^contributing]: CONTRIBUTING.md
