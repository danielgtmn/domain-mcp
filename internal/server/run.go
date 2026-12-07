package server

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/danielgtmn/domain-mcp/check"
)

// Run serves MCP on the configured transport until ctx ends: stdio for
// local clients, or HTTP (streamable HTTP or SSE) with the landing page and
// health checks.
func Run(ctx context.Context, cfg Config, version string, log *slog.Logger) error {
	check.Version = version
	c := check.New(check.Config{})

	if cfg.Transport == TransportStdio {
		srv := NewMCPServer(c, version, cfg.PublicHost)
		return srv.Run(ctx, &sdk.StdioTransport{})
	}

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	hs := &http.Server{
		Addr:              addr,
		Handler:           NewHandler(cfg, c, version, log),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", addr, "transport", string(cfg.Transport), "path", cfg.Path, "public_host", cfg.PublicHost)
		errc <- hs.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := hs.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
