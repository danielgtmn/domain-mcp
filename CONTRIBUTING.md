# Contributing to domain-mcp

Thanks for helping. domain-mcp is small on purpose, so a short heads-up before larger work (a new tool, a change to what the tools return) saves everyone time.

## Before you start

- **Bugs and concrete features:** [issues](https://github.com/danielgtmn/domain-mcp/issues). For anything bigger than a small fix, comment on the issue (or open one) first.
- **Security problems:** never in public, see [SECURITY.md](SECURITY.md).

## Setting up

You need Go (the version in `go.mod`), and shellcheck for `make lint`. The tests need no network: RDAP and WHOIS run against fakes.

```sh
make test     # go vet + go test -race
make live     # the same checks against real registries (network)
make fuzz     # the input normaliser for a minute
make lint     # shellcheck, script tests, actionlint
make docker   # build the image
```

## Making a change

1. Fork, then branch from `main`.
2. Read [AGENTS.md](AGENTS.md): the rules that are easy to break, above all that the tool answers are a public contract used by the hosted instance.
3. Add tests with the change, and update the documentation in `wiki/` (and the README where it covers the same thing) and the knowledge bundle in `.okf/` (then `make okf`) in the same pull request.
4. Run `make test` and `make lint`. For changes to the checks, also run `make live` and say in the pull request that you did.

## Pull requests

- The title follows [Conventional Commits](https://www.conventionalcommits.org): `feat: …`, `fix: …`, `docs: …`, `chore: …`, with an optional scope like `fix(check): …`. The same applies to every commit; the `commits` check enforces it.
- Reference the issue (`Closes #12`).

## Releases

Maintainers publish a GitHub Release with tag `vX.Y.Z`; the Release Docker Image workflow builds the multi-arch image with that version and pushes it to GHCR. The tag also makes `go get github.com/danielgtmn/domain-mcp@vX.Y.Z` work.

## License

domain-mcp is licensed under the [MIT License](LICENSE). By contributing, you agree that your contribution is licensed under the same terms.
