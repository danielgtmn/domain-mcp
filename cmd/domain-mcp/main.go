// Command domain-mcp is an MCP server that checks whether domain names are
// available or registered.
//
// Without configuration it speaks MCP over stdin/stdout for local clients.
// With MCP_TRANSPORT=streamable-http it serves MCP at MCP_PATH (default
// /mcp) on MCP_HOST:MCP_PORT, plus a landing page, /info, /api/check and
// /health. See the wiki page Configuration for every setting.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/danielgtmn/domain-mcp/internal/server"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version", "-v":
			fmt.Println(version)
			return
		}
	}
	// Logs go to stderr: on stdio, stdout carries the protocol.
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx, server.Load(nil), version, log); err != nil {
		log.Error("domain-mcp stopped", "err", err)
		os.Exit(1)
	}
}
