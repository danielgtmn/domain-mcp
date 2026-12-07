package server

import (
	"os"
	"strconv"
	"strings"
)

// DefaultPublicHost is the hosted instance; also the default allowed Host.
const DefaultPublicHost = "domain.mcp.danielgtmn.com"

// legacyPublicHosts stay allowed as aliases of the hosted instance.
var legacyPublicHosts = []string{"domain-mcp.gietmanic.com"}

// Transport is how MCP clients reach the server.
type Transport string

const (
	TransportStdio Transport = "stdio"
	TransportHTTP  Transport = "streamable-http"
	TransportSSE   Transport = "sse"
)

// Config is read from the environment (Load). Names and defaults are those
// of the earlier version, so existing deployments keep working.
type Config struct {
	Transport  Transport // MCP_TRANSPORT: stdio (default), streamable-http/http, sse
	Host       string    // MCP_HOST or HOST, default 127.0.0.1
	Port       int       // MCP_PORT or PORT, default 8000
	Path       string    // MCP_PATH, default /mcp
	PublicHost string    // MCP_PUBLIC_HOST, default domain.mcp.danielgtmn.com
	Stateless  bool      // MCP_STATELESS_HTTP, default true
	APIKey     string    // DOMAIN_MCP_API_KEY or MCP_API_KEY
	// AllowedHosts and AllowedOrigins are added to the derived lists
	// (MCP_ALLOWED_HOSTS, MCP_ALLOWED_ORIGINS, comma-separated).
	AllowedHosts   []string
	AllowedOrigins []string
	// NoRebindingProtection turns the Host and Origin checks off
	// (MCP_DISABLE_DNS_REBINDING_PROTECTION; not recommended).
	NoRebindingProtection bool
}

// Load reads the configuration from the environment. Empty values count as
// unset.
func Load(getenv func(string) string) Config {
	if getenv == nil {
		getenv = os.Getenv
	}
	env := func(name, def string) string {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			return v
		}
		return def
	}
	c := Config{
		Host:       env("MCP_HOST", env("HOST", "127.0.0.1")),
		Path:       env("MCP_PATH", "/mcp"),
		PublicHost: env("MCP_PUBLIC_HOST", DefaultPublicHost),
		Stateless:  envBool(env("MCP_STATELESS_HTTP", ""), true),
		APIKey:     env("DOMAIN_MCP_API_KEY", env("MCP_API_KEY", "")),

		AllowedHosts:          splitList(env("MCP_ALLOWED_HOSTS", "")),
		AllowedOrigins:        splitList(env("MCP_ALLOWED_ORIGINS", "")),
		NoRebindingProtection: envBool(env("MCP_DISABLE_DNS_REBINDING_PROTECTION", ""), false),
	}
	port, err := strconv.Atoi(env("MCP_PORT", env("PORT", "8000")))
	if err != nil || port <= 0 || port > 65535 {
		port = 8000
	}
	c.Port = port

	switch t := strings.ReplaceAll(strings.ToLower(env("MCP_TRANSPORT", "stdio")), "_", "-"); t {
	case "http", "streamable-http", "streamablehttp":
		c.Transport = TransportHTTP
	case "sse":
		c.Transport = TransportSSE
	default:
		c.Transport = TransportStdio
	}
	return c
}

func envBool(v string, def bool) bool {
	if v == "" {
		return def
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// allowedHosts is the Host allowlist of the MCP endpoint: the public host
// first, the extra hosts, the legacy aliases, then the public host with
// any port and localhost (health checks, local clients).
func (c Config) allowedHosts() []string {
	hosts := append([]string{}, c.AllowedHosts...)
	if !contains(hosts, c.PublicHost) {
		hosts = append([]string{c.PublicHost}, hosts...)
	}
	for _, l := range legacyPublicHosts {
		if !contains(hosts, l) {
			hosts = append(hosts, l)
		}
	}
	return append(hosts, c.PublicHost+":*", "localhost", "localhost:*", "127.0.0.1", "127.0.0.1:*")
}

// allowedOrigins is the Origin allowlist of the MCP endpoint.
func (c Config) allowedOrigins() []string {
	origins := []string{"https://" + c.PublicHost, "http://" + c.PublicHost, "http://localhost:*", "http://127.0.0.1:*"}
	for _, l := range legacyPublicHosts {
		origins = append(origins, "https://"+l)
	}
	return append(origins, c.AllowedOrigins...)
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// matchAllowed reports whether value is in the list; "x:*" entries allow
// x with any port.
func matchAllowed(value string, allowed []string) bool {
	for _, a := range allowed {
		if value == a {
			return true
		}
		if base, ok := strings.CutSuffix(a, ":*"); ok && strings.HasPrefix(value, base+":") {
			return true
		}
	}
	return false
}
