# syntax=docker/dockerfile:1
#
# domain-mcp as one small container. Default: MCP over streamable HTTP on
# port 8000 at /mcp, with the landing page and /health. For local stdio
# clients: docker run -i --rm -e MCP_TRANSPORT=stdio <image>
#
#   docker build -t domain-mcp .
#   docker run --rm -p 8000:8000 domain-mcp
#
# The build stage runs on the build machine and cross-compiles, so a
# multi-arch build only emulates the few commands of the last stage.

# Raise GO_IMAGE together with the go line in go.mod.
ARG GO_IMAGE=golang:1.26-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab
ARG RUNTIME_IMAGE=alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS build
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/domain-mcp ./cmd/domain-mcp

FROM ${RUNTIME_IMAGE}
ARG VERSION=dev
ARG REVISION=
LABEL org.opencontainers.image.title="domain-mcp" \
      org.opencontainers.image.description="MCP server for domain availability checks (RDAP + WHOIS)" \
      org.opencontainers.image.source="https://github.com/danielgtmn/domain-mcp" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"

# ca-certificates: HTTPS to the RDAP services. curl: Coolify runs its
# health check with curl inside the container.
RUN apk add --no-cache ca-certificates curl \
    && adduser -D -H -u 1000 -s /sbin/nologin appuser

COPY --from=build /out/domain-mcp /usr/local/bin/domain-mcp

ENV MCP_TRANSPORT=streamable-http \
    MCP_HOST=0.0.0.0 \
    MCP_PORT=8000 \
    MCP_PATH=/mcp \
    MCP_PUBLIC_HOST=domain.mcp.danielgtmn.com \
    MCP_STATELESS_HTTP=true

USER appuser

EXPOSE 8000

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD curl -fsS http://127.0.0.1:8000/health || exit 1

ENTRYPOINT ["domain-mcp"]
