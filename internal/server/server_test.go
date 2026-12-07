package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/danielgtmn/domain-mcp/check"
)

// Nothing here reaches the network: only invalid input is checked, which
// never leaves the process.

func testConfig() Config {
	return Load(func(string) string { return "" })
}

func newTestHandler(t *testing.T, cfg Config) http.Handler {
	t.Helper()
	cfg.Transport = TransportHTTP
	return NewHandler(cfg, check.New(check.Config{}), "1.2.3", nil)
}

func get(t *testing.T, h http.Handler, target string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestLoadDefaults(t *testing.T) {
	c := testConfig()
	if c.Transport != TransportStdio || c.Host != "127.0.0.1" || c.Port != 8000 || c.Path != "/mcp" ||
		c.PublicHost != DefaultPublicHost || !c.Stateless || c.APIKey != "" || c.NoRebindingProtection {
		t.Errorf("defaults = %+v", c)
	}
}

func TestLoadEnv(t *testing.T) {
	env := map[string]string{
		"MCP_TRANSPORT": "streamable_http", "HOST": "0.0.0.0", "PORT": "9000", "MCP_PATH": "/x",
		"MCP_PUBLIC_HOST": "d.example", "MCP_STATELESS_HTTP": "false", "MCP_API_KEY": "k",
		"MCP_ALLOWED_HOSTS": " a.example , b.example ", "MCP_ALLOWED_ORIGINS": "https://o.example",
		"MCP_DISABLE_DNS_REBINDING_PROTECTION": "yes",
	}
	c := Load(func(k string) string { return env[k] })
	if c.Transport != TransportHTTP || c.Host != "0.0.0.0" || c.Port != 9000 || c.Path != "/x" ||
		c.PublicHost != "d.example" || c.Stateless || c.APIKey != "k" || !c.NoRebindingProtection ||
		!slices.Equal(c.AllowedHosts, []string{"a.example", "b.example"}) ||
		!slices.Equal(c.AllowedOrigins, []string{"https://o.example"}) {
		t.Errorf("config = %+v", c)
	}
	// MCP_* wins over HOST/PORT, DOMAIN_MCP_API_KEY over MCP_API_KEY.
	env["MCP_HOST"], env["MCP_PORT"], env["DOMAIN_MCP_API_KEY"], env["MCP_TRANSPORT"] = "::1", "7000", "d", "sse"
	c = Load(func(k string) string { return env[k] })
	if c.Host != "::1" || c.Port != 7000 || c.APIKey != "d" || c.Transport != TransportSSE {
		t.Errorf("config = %+v", c)
	}
}

func TestLandingPage(t *testing.T) {
	h := newTestHandler(t, testConfig())
	rec := get(t, h, "/", "Accept", "text/html,application/xhtml+xml")
	body := rec.Body.String()
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("status %d, type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, want := range []string{"https://domain.mcp.danielgtmn.com/mcp", "https://danielgtmn.com", "See if a name is registered", "v1.2.3"} {
		if !strings.Contains(body, want) {
			t.Errorf("landing page lacks %q", want)
		}
	}
	if strings.Contains(body, "{{") {
		t.Error("landing page has an unfilled placeholder")
	}
}

func TestRootAndInfoJSON(t *testing.T) {
	h := newTestHandler(t, testConfig())
	for _, target := range []string{"/", "/info"} {
		for _, accept := range []string{"application/json", "*/*", ""} {
			rec := get(t, h, target, "Accept", accept)
			var p map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatalf("%s (%s): %v", target, accept, err)
			}
			want := map[string]string{
				"name": "domain-mcp", "version": "1.2.3", "transport": "streamable-http", "mcp_endpoint": "/mcp",
				"docs": DocsURL, "site": SiteURL, "url": "https://domain.mcp.danielgtmn.com/mcp",
			}
			for k, v := range want {
				if p[k] != v {
					t.Errorf("%s %s = %q, want %q", target, k, p[k], v)
				}
			}
		}
	}
}

func TestHealth(t *testing.T) {
	h := newTestHandler(t, testConfig())
	for _, p := range []string{"/health", "/healthz"} {
		rec := get(t, h, p)
		if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
			t.Errorf("%s: %d %s", p, rec.Code, rec.Body)
		}
	}
}

func TestAPICheck(t *testing.T) {
	h := newTestHandler(t, testConfig())
	rec := get(t, h, "/api/check")
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"error":"missing_domain"`) {
		t.Errorf("missing domain: %d %s", rec.Code, rec.Body)
	}
	rec = get(t, h, "/api/check?domain=not-a-domain")
	var r map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || r["status"] != "invalid" || r["method"] != "none" {
		t.Errorf("invalid: %d %s", rec.Code, rec.Body)
	}
	if _, ok := r["raw"]; ok {
		t.Error("raw in /api/check")
	}
}

func TestAssets(t *testing.T) {
	h := newTestHandler(t, testConfig())
	rec := get(t, h, "/assets/logo.png")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Body.Len() < 100 {
		t.Errorf("logo: %d %q %d bytes", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	rec = get(t, h, "/assets/fonts/public-sans-400.woff2")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "font/woff2" ||
		rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Errorf("font: %d %v", rec.Code, rec.Header())
	}
	for _, p := range []string{"/assets/missing.png", "/assets/../tools.go", "/assets/%2e%2e/tools.go", "/assets/fonts/../../http.go"} {
		rec := get(t, h, p)
		if rec.Code != 404 && rec.Code != 301 && rec.Code != 307 {
			t.Errorf("%s: %d", p, rec.Code)
		}
		if rec.Code == 200 {
			t.Errorf("%s served", p)
		}
	}
}

func TestAPIKey(t *testing.T) {
	cfg := testConfig()
	cfg.APIKey = "secret"
	h := newTestHandler(t, cfg)

	for _, p := range []string{"/", "/health", "/healthz", "/info", "/assets/logo.png", "/api/check?domain=x"} {
		if rec := get(t, h, p); rec.Code == 401 {
			t.Errorf("%s needs a key", p)
		}
	}
	init := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	post := func(header ...string) int {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(init))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == 401 && !strings.Contains(rec.Body.String(), `"error":"unauthorized"`) {
			t.Errorf("401 body: %s", rec.Body)
		}
		return rec.Code
	}
	if c := post(); c != 401 {
		t.Errorf("no key: %d", c)
	}
	if c := post("Authorization", "Bearer wrong"); c != 401 {
		t.Errorf("wrong key: %d", c)
	}
	if c := post("Authorization", "bearer secret"); c == 401 {
		t.Error("bearer refused")
	}
	if c := post("X-API-Key", "secret"); c == 401 {
		t.Error("X-API-Key refused")
	}
}

func TestTransportSecurity(t *testing.T) {
	h := newTestHandler(t, testConfig())
	do := func(host, origin, ctype string) int {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		req.Host = host
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Accept", "application/json, text/event-stream")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	tests := []struct {
		host, origin, ctype string
		want                int
	}{
		{"evil.example", "", "application/json", 421},
		{"domain.mcp.danielgtmn.com", "https://evil.example", "application/json", 403},
		{"domain.mcp.danielgtmn.com", "", "text/plain", 400},
		{"domain.mcp.danielgtmn.com", "https://domain.mcp.danielgtmn.com", "application/json", 200},
		{"domain-mcp.gietmanic.com", "", "application/json", 200},
		{"localhost:8000", "http://localhost:6274", "application/json", 200},
		{"domain.mcp.danielgtmn.com:443", "", "application/json", 200},
	}
	for _, tt := range tests {
		if got := do(tt.host, tt.origin, tt.ctype); got != tt.want {
			t.Errorf("host %q origin %q type %q: %d, want %d", tt.host, tt.origin, tt.ctype, got, tt.want)
		}
	}

	cfg := testConfig()
	cfg.NoRebindingProtection = true
	h = newTestHandler(t, cfg)
	if got := do("evil.example", "https://evil.example", "application/json"); got != 200 {
		t.Errorf("protection off: %d", got)
	}
}

func connect(t *testing.T) *sdk.ClientSession {
	t.Helper()
	srv := NewMCPServer(check.New(check.Config{}), "1.2.3", DefaultPublicHost)
	ct, st := sdk.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestToolsContract(t *testing.T) {
	cs := connect(t)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		required []string
		props    map[string]string // name -> type
		defaults map[string]string
	}{
		"check_domain":        {[]string{"domain"}, map[string]string{"domain": "string", "include_raw": "boolean", "use_cache": "boolean"}, map[string]string{"include_raw": "false", "use_cache": "true"}},
		"check_domains":       {[]string{"domains"}, map[string]string{"domains": "array", "include_raw": "boolean", "use_cache": "boolean"}, map[string]string{"include_raw": "false", "use_cache": "true"}},
		"domain_info":         {[]string{"domain"}, map[string]string{"domain": "string", "include_raw": "boolean"}, map[string]string{"include_raw": "false"}},
		"list_supported_tlds": {nil, map[string]string{}, nil},
		"clear_domain_cache":  {nil, map[string]string{}, nil},
	}
	if len(res.Tools) != len(want) {
		t.Errorf("%d tools", len(res.Tools))
	}
	for _, tool := range res.Tools {
		w, ok := want[tool.Name]
		if !ok {
			t.Errorf("unexpected tool %s", tool.Name)
			continue
		}
		b, _ := json.Marshal(tool.InputSchema)
		var s struct {
			Required   []string `json:"required"`
			Properties map[string]struct {
				Type    any             `json:"type"`
				Default json.RawMessage `json:"default"`
			} `json:"properties"`
		}
		_ = json.Unmarshal(b, &s)
		if !slices.Equal(s.Required, w.required) {
			t.Errorf("%s required = %v, want %v", tool.Name, s.Required, w.required)
		}
		if len(s.Properties) != len(w.props) {
			t.Errorf("%s properties = %s", tool.Name, b)
		}
		for name, typ := range w.props {
			if p, ok := s.Properties[name]; !ok || p.Type != typ {
				t.Errorf("%s.%s = %+v, want type %s", tool.Name, name, p, typ)
			}
			if d := w.defaults[name]; d != "" && string(s.Properties[name].Default) != d {
				t.Errorf("%s.%s default = %s, want %s", tool.Name, name, s.Properties[name].Default, d)
			}
		}
		ob, _ := json.Marshal(tool.OutputSchema)
		if !strings.Contains(string(ob), `"type":"object"`) {
			t.Errorf("%s output schema = %s", tool.Name, ob)
		}
	}
}

func callTool(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) (map[string]any, string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	text := ""
	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*sdk.TextContent); ok {
			text = tc.Text
		}
	}
	var structured map[string]any
	if res.StructuredContent != nil {
		b, _ := json.Marshal(res.StructuredContent)
		_ = json.Unmarshal(b, &structured)
	}
	return structured, text, res.IsError
}

func TestCheckDomainInvalid(t *testing.T) {
	cs := connect(t)
	out, text, isErr := callTool(t, cs, "check_domain", map[string]any{"domain": "not-a-domain"})
	if isErr || out["status"] != "invalid" || out["available"] != nil || out["method"] != "none" {
		t.Fatalf("got %v", out)
	}
	if _, ok := out["raw"]; ok {
		t.Error("raw without include_raw")
	}
	// The text is the same object, indented like before.
	var fromText map[string]any
	if err := json.Unmarshal([]byte(text), &fromText); err != nil || fromText["status"] != "invalid" {
		t.Errorf("text = %q", text)
	}
	if !strings.Contains(text, "\n  \"domain\": ") {
		t.Errorf("text not indented: %q", text)
	}

	out, _, _ = callTool(t, cs, "check_domain", map[string]any{"domain": "not-a-domain", "include_raw": true})
	if raw, ok := out["raw"]; !ok || raw != nil {
		t.Errorf("raw with include_raw = %v (present %v)", raw, ok)
	}

	_, _, isErr = callTool(t, cs, "check_domain", map[string]any{})
	if !isErr {
		t.Error("missing domain accepted")
	}
}

func TestCheckDomains(t *testing.T) {
	cs := connect(t)
	out, _, _ := callTool(t, cs, "check_domains", map[string]any{"domains": []string{}})
	if _, ok := out["truncated"]; ok || out["count"] != 0.0 {
		t.Errorf("empty = %v", out)
	}

	names := make([]string, 55)
	for i := range names {
		names[i] = "bad_name.com"
	}
	out, _, _ = callTool(t, cs, "check_domains", map[string]any{"domains": names})
	if out["count"] != 50.0 || out["truncated"] != true || out["other"] != 50.0 || out["available"] != 0.0 || out["registered"] != 0.0 {
		t.Errorf("bulk = count %v truncated %v other %v", out["count"], out["truncated"], out["other"])
	}
	if rs, _ := out["results"].([]any); len(rs) != 50 {
		t.Errorf("%d results", len(rs))
	}

	out, _, _ = callTool(t, cs, "check_domains", map[string]any{"domains": []string{"x"}})
	if out["truncated"] != false {
		t.Errorf("truncated = %v", out["truncated"])
	}
}

func TestDomainInfoAndClearCache(t *testing.T) {
	cs := connect(t)
	out, _, _ := callTool(t, cs, "domain_info", map[string]any{"domain": "x"})
	if out["status"] != "invalid" {
		t.Errorf("domain_info = %v", out)
	}
	if _, ok := out["note"]; ok {
		t.Error("note for an invalid name")
	}
	out, _, _ = callTool(t, cs, "clear_domain_cache", nil)
	if out["status"] != "ok" || out["message"] != "Domain check cache cleared" {
		t.Errorf("clear = %v", out)
	}
}

func TestInfoNote(t *testing.T) {
	b, err := json.Marshal(infoOut{Result: check.Result{Domain: "a.com"}, Note: "free <now>"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `,"note":`) {
		t.Errorf("note is not the last field: %s", b)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil || m["domain"] != "a.com" || m["note"] != "free <now>" {
		t.Errorf("JSON = %s", b)
	}
}

func TestMCPOverHTTP(t *testing.T) {
	srv := httptest.NewServer(newTestHandler(t, testConfig()))
	defer srv.Close()
	ctx := context.Background()
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).
		Connect(ctx, &sdk.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	if got := cs.InitializeResult().ServerInfo; got.Name != "domain-mcp" || got.Version != "1.2.3" {
		t.Errorf("server info = %+v", got)
	}
	if !strings.Contains(cs.InitializeResult().Instructions, "not a purchase guarantee") {
		t.Error("instructions missing")
	}
	out, _, _ := callTool(t, cs, "check_domain", map[string]any{"domain": "-x.com"})
	if out["status"] != "invalid" {
		t.Errorf("got %v", out)
	}

	resp, err := http.Get(srv.URL + "/nope")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("/nope: %d", resp.StatusCode)
	}
}
