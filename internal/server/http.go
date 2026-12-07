package server

import (
	"bytes"
	"crypto/subtle"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/danielgtmn/domain-mcp/check"
)

// DocsURL and SiteURL appear on the landing page and in /info.
const (
	DocsURL = "https://github.com/danielgtmn/domain-mcp"
	SiteURL = "https://danielgtmn.com"
)

//go:embed web
var webFS embed.FS

var mediaTypes = map[string]string{
	".woff2": "font/woff2",
	".png":   "image/png",
	".ico":   "image/x-icon",
	".html":  "text/html; charset=utf-8",
}

// Handler is the HTTP side: the MCP endpoint, the landing page, /info,
// /api/check, /assets/ and the health checks.
type Handler struct {
	cfg     Config
	checker *check.Checker
	version string
	mcp     http.Handler
	log     *slog.Logger
}

// NewHandler builds the HTTP handler for the streamable HTTP or SSE transport.
func NewHandler(cfg Config, c *check.Checker, version string, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	srv := NewMCPServer(c, version, cfg.PublicHost)
	getServer := func(*http.Request) *sdk.Server { return srv }

	var mcpHandler http.Handler
	mcpPath := cfg.Path
	if cfg.Transport == TransportSSE {
		// SSE clients open GET /sse and post to the address the stream names.
		mcpPath = "/sse"
		mcpHandler = sdk.NewSSEHandler(getServer, &sdk.SSEOptions{DisableLocalhostProtection: true})
	} else {
		mcpHandler = sdk.NewStreamableHTTPHandler(getServer, &sdk.StreamableHTTPOptions{
			Stateless: cfg.Stateless,
			Logger:    log,
			// The Host and Origin allowlist below replaces the SDK's
			// localhost-only rule: the server sits behind a proxy with a
			// public Host.
			DisableLocalhostProtection: true,
		})
	}

	h := &Handler{cfg: cfg, checker: c, version: version, log: log}
	h.mcp = transportSecurity(cfg, mcpHandler)

	mux := http.NewServeMux()
	mux.Handle(mcpPath, h.mcp)
	mux.HandleFunc("GET /{$}", h.root)
	mux.HandleFunc("GET /info", h.info)
	mux.HandleFunc("GET /api/check", h.apiCheck)
	mux.HandleFunc("GET /assets/{name...}", h.asset)
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("GET /healthz", health)

	var out http.Handler = mux
	if cfg.APIKey != "" {
		out = apiKey(cfg.APIKey, out)
	}
	return out
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type infoPayload struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Transport   string `json:"transport"`
	MCPEndpoint string `json:"mcp_endpoint"`
	Docs        string `json:"docs"`
	Site        string `json:"site"`
	URL         string `json:"url"`
}

func (h *Handler) infoPayload() infoPayload {
	return infoPayload{
		Name:        "domain-mcp",
		Version:     h.version,
		Transport:   "streamable-http",
		MCPEndpoint: h.cfg.Path,
		Docs:        DocsURL,
		Site:        SiteURL,
		URL:         "https://" + h.cfg.PublicHost + h.cfg.Path,
	}
}

// wantsHTML: browsers ask for text/html; programs get JSON.
func wantsHTML(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html")
}

func (h *Handler) root(w http.ResponseWriter, r *http.Request) {
	if !wantsHTML(r) {
		writeJSON(w, http.StatusOK, h.infoPayload())
		return
	}
	page, err := RenderLanding(h.cfg.PublicHost, h.cfg.Path, h.version)
	if err != nil {
		h.log.Error("landing page", "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}

// RenderLanding fills the landing page template.
func RenderLanding(host, mcpPath, version string) ([]byte, error) {
	tpl, err := webFS.ReadFile("web/index.html")
	if err != nil {
		return nil, err
	}
	r := strings.NewReplacer(
		"{{HOST}}", host,
		"{{MCP_URL}}", "https://"+host+mcpPath,
		"{{VERSION}}", version,
		"{{DOCS}}", DocsURL,
		"{{SITE}}", SiteURL,
	)
	return []byte(r.Replace(string(tpl))), nil
}

func (h *Handler) info(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.infoPayload())
}

func (h *Handler) apiCheck(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.URL.Query().Get("domain"))
	if domain == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing_domain", "message": "Pass ?domain=example.com"})
		return
	}
	writeJSON(w, http.StatusOK, h.checker.Check(r.Context(), domain, check.Options{}))
}

// asset serves a file of web/. The embedded file system cannot reach
// anything outside it.
func (h *Handler) asset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	clean := path.Clean("/" + name)
	if clean != "/"+name || name == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	data, err := fs.ReadFile(webFS, "web"+clean)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	ext := path.Ext(clean)
	ct, ok := mediaTypes[ext]
	if !ok {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	if ext == ".woff2" {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeContent(w, r, clean, time.Time{}, bytes.NewReader(data))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := marshalNoEscape(v)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// openPaths need no API key: health checks, the landing page and the
// browser lookup.
var openPaths = map[string]bool{"/": true, "/health": true, "/healthz": true, "/ready": true, "/info": true, "/api/check": true}

// apiKey requires "Authorization: Bearer <key>" or "X-API-Key: <key>"
// everywhere except openPaths and /assets/.
func apiKey(key string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if openPaths[r.URL.Path] || strings.HasPrefix(r.URL.Path, "/assets/") {
			next.ServeHTTP(w, r)
			return
		}
		token := ""
		auth := r.Header.Get("Authorization")
		if len(auth) >= 7 && strings.EqualFold(auth[:7], "bearer ") {
			token = strings.TrimSpace(auth[7:])
		} else if x := r.Header.Get("X-API-Key"); x != "" {
			token = strings.TrimSpace(x)
		}
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(key)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized", "message": "Valid API key required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// transportSecurity guards the MCP endpoint against DNS rebinding: POST
// needs a JSON body, Host must be allowed (421 otherwise) and a present
// Origin must be allowed (403 otherwise).
func transportSecurity(cfg Config, next http.Handler) http.Handler {
	hosts, origins := cfg.allowedHosts(), cfg.allowedOrigins()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			ct := strings.ToLower(r.Header.Get("Content-Type"))
			if !strings.HasPrefix(ct, "application/json") {
				http.Error(w, "Invalid Content-Type header", http.StatusBadRequest)
				return
			}
		}
		if !cfg.NoRebindingProtection {
			if r.Host == "" || !matchAllowed(r.Host, hosts) {
				http.Error(w, "Invalid Host header", http.StatusMisdirectedRequest)
				return
			}
			if o := r.Header.Get("Origin"); o != "" && !matchAllowed(o, origins) {
				http.Error(w, "Invalid Origin header", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
