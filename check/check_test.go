package check

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// registry is a fake RDAP service and WHOIS servers. The RDAP answers
// follow RFC 9083; the registry answer for taken.com points to a registrar
// service ("related" link) like Verisign does.
type registry struct {
	t     *testing.T
	srv   *httptest.Server
	hits  atomic.Int64
	whois map[string]func(query string) string // server -> answer
	mu    sync.Mutex
	asked []string // WHOIS servers asked, in order
}

func newRegistry(t *testing.T) *registry {
	r := &registry{t: t, whois: map[string]func(string) string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /dns.json", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"description":"test bootstrap","version":"1.0","services":[
			[["com","net"],["%[1]s/com/"]],
			[["plain"],["http://plain.example/"]]
		]}`, r.srv.URL)
	})
	mux.HandleFunc("GET /com/domain/{name}", func(w http.ResponseWriter, req *http.Request) {
		r.hits.Add(1)
		switch req.PathValue("name") {
		case "taken.com":
			w.Header().Set("Content-Type", "application/rdap+json")
			fmt.Fprintf(w, `{
				"objectClassName": "domain", "handle": "123_DOMAIN_COM-VRSN", "ldhName": "TAKEN.COM",
				"port43": "whois.verisign-grs.com",
				"status": ["client transfer prohibited", "active"],
				"nameservers": [
					{"objectClassName": "nameserver", "ldhName": "NS1.TAKEN.COM."},
					{"objectClassName": "nameserver", "ldhName": "ns2.taken.com"},
					{"objectClassName": "entity", "ldhName": "ignored.example"}
				],
				"events": [
					{"eventAction": "registration", "eventDate": "1997-09-15T04:00:00Z"},
					{"eventAction": "expiration", "eventDate": "2028-09-14T04:00:00.5Z"},
					{"eventAction": "last changed", "eventDate": "2019-09-09T15:39:04+02:00"}
				],
				"links": [
					{"rel": "self", "href": "%[1]s/com/domain/taken.com"},
					{"rel": "related", "type": "text/html", "href": "https://registrar.example/whois"},
					{"rel": "related", "type": "application/rdap+json", "href": "%[1]s/registrar/domain/taken.com"}
				],
				"entities": [{"objectClassName": "entity", "handle": "292", "roles": ["registrar"],
					"vcardArray": ["vcard", [["version", {}, "text", "4.0"], ["fn", {}, "text", "Registry View Registrar"]]]}]
			}`, r.srv.URL)
		case "ratelimited.com":
			w.WriteHeader(http.StatusTooManyRequests)
		case "broken.com":
			w.WriteHeader(http.StatusBadGateway)
		case "notdomain.com":
			fmt.Fprint(w, `{"objectClassName": "entity", "handle": "X"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	mux.HandleFunc("GET /registrar/domain/taken.com", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{
			"objectClassName": "domain", "ldhName": "taken.com",
			"events": [{"eventAction": "registration", "eventDate": "1997-09-15T07:00:00Z"}],
			"entities": [
				{"objectClassName": "entity", "handle": "2", "roles": ["registrar"],
				 "vcardArray": ["vcard", [["fn", {}, "text", "Example Registrar, Inc."]]],
				 "entities": [{"objectClassName": "entity", "roles": ["abuse"],
				   "vcardArray": ["vcard", [["fn", {}, "text", ""], ["email", {}, "text", "abuse@registrar.example"]]]}]},
				{"objectClassName": "entity", "roles": ["registrant"],
				 "vcardArray": ["vcard", [["org", {}, "text", "Example Org"]]]}
			]
		}`)
	})
	r.srv = httptest.NewTLSServer(mux)
	t.Cleanup(r.srv.Close)

	r.whois["whois.iana.org"] = func(q string) string {
		switch q {
		case "eu":
			return "domain:       EU\n\nwhois:        whois.eu\n\nstatus:       ACTIVE\n"
		case "zz":
			return "domain:       ZZ\nstatus:       ACTIVE\n"
		}
		return "% no such TLD\n"
	}
	r.whois["whois.eu"] = func(q string) string {
		switch q {
		case "taken.eu":
			return "Domain: taken.eu\n\nRegistrar:\n        Name: Example Registrar\n\nName servers:\n        ns1.taken.eu\n"
		case "odd.eu":
			return "% something unreadable\n"
		}
		return "Domain: " + q + "\nStatus: AVAILABLE\n"
	}
	return r
}

// dial connects to the fake WHOIS servers over an in-memory pipe.
func (r *registry) dial(_ context.Context, server string) (net.Conn, error) {
	r.mu.Lock()
	r.asked = append(r.asked, server)
	r.mu.Unlock()
	answer, ok := r.whois[server]
	if !ok {
		return nil, errors.New("connection refused")
	}
	client, srv := net.Pipe()
	go func() {
		defer srv.Close()
		q, _ := bufio.NewReader(srv).ReadString('\n')
		_, _ = srv.Write([]byte(answer(strings.TrimSpace(q))))
	}()
	return client, nil
}

func (r *registry) checker(cfg Config) *Checker {
	cfg.HTTPClient = r.srv.Client()
	cfg.BootstrapURL = r.srv.URL + "/dns.json"
	cfg.dial = r.dial
	return New(cfg)
}

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestRegisteredViaRDAP(t *testing.T) {
	reg := newRegistry(t)
	c := reg.checker(Config{})
	r := c.Check(context.Background(), "Taken.com", Options{})

	if r.Status != StatusRegistered || r.Method != MethodRDAP || r.Available == nil || *r.Available {
		t.Fatalf("got %s/%s available=%v", r.Status, r.Method, r.Available)
	}
	// The registrar's answer is laid over the registry's.
	if got := str(r.Registrar); got != "Example Registrar, Inc." {
		t.Errorf("registrar = %q", got)
	}
	if got := str(r.Registrant); got != "Example Org" {
		t.Errorf("registrant = %q", got)
	}
	if got := strings.Join(r.Nameservers, ","); got != "ns1.taken.com,ns2.taken.com" {
		t.Errorf("nameservers = %q", got)
	}
	if got := strings.Join(r.StatusCodes, ","); got != "client transfer prohibited,active" {
		t.Errorf("status codes = %q", got)
	}
	if got := str(r.Created); got != "1997-09-15T07:00:00+00:00" {
		t.Errorf("created = %q", got)
	}
	if got := str(r.Expires); got != "2028-09-14T04:00:00.500000+00:00" {
		t.Errorf("expires = %q", got)
	}
	if got := str(r.Updated); got != "2019-09-09T15:39:04+02:00" {
		t.Errorf("updated = %q", got)
	}
	if got := str(r.WhoisServer); got != "whois.verisign-grs.com" {
		t.Errorf("whois server = %q", got)
	}
	if got := str(r.RDAPURL); got != reg.srv.URL+"/com/domain/taken.com" {
		t.Errorf("rdap url = %q", got)
	}
	if r.Raw != nil {
		t.Errorf("raw without IncludeRaw: %s", r.Raw)
	}
	if r.CheckedAt == nil || !strings.HasSuffix(*r.CheckedAt, "+00:00") {
		t.Errorf("checked_at = %q", str(r.CheckedAt))
	}
}

func TestIncludeRaw(t *testing.T) {
	reg := newRegistry(t)
	c := reg.checker(Config{})
	r := c.Check(context.Background(), "taken.com", Options{IncludeRaw: true})
	var raw struct {
		Handle   string                      `json:"handle"`
		Type     string                      `json:"type"`
		Entities map[string][]map[string]any `json:"entities"`
	}
	if err := json.Unmarshal(r.Raw, &raw); err != nil {
		t.Fatalf("raw: %v (%s)", err, r.Raw)
	}
	if raw.Handle != "123_DOMAIN_COM-VRSN" || raw.Type != "domain" {
		t.Errorf("raw = %s", r.Raw)
	}
	// An empty vCard field is kept as "" (as before).
	abuse := raw.Entities["abuse"]
	if len(abuse) != 1 || abuse[0]["name"] != "" || abuse[0]["email"] != "abuse@registrar.example" {
		t.Errorf("abuse entity = %v", abuse)
	}

	// A result without raw data says so with null.
	r = c.Check(context.Background(), "free.com", Options{IncludeRaw: true})
	if string(r.Raw) != "null" {
		t.Errorf("raw for a free name = %s", r.Raw)
	}
	b, _ := json.Marshal(r)
	if !strings.Contains(string(b), `"raw":null`) {
		t.Errorf("JSON = %s", b)
	}
	r = c.Check(context.Background(), "free.com", Options{})
	b, _ = json.Marshal(r)
	if strings.Contains(string(b), `"raw"`) {
		t.Errorf("raw without IncludeRaw: %s", b)
	}
}

func TestAvailableViaRDAP(t *testing.T) {
	reg := newRegistry(t)
	r := reg.checker(Config{}).Check(context.Background(), "free.com", Options{})
	if r.Status != StatusAvailable || !r.IsAvailable() || r.Method != MethodRDAP {
		t.Fatalf("got %+v", r)
	}
	if got := str(r.Message); got != "No RDAP record found — domain appears available" {
		t.Errorf("message = %q", got)
	}
	if r.Error != nil || r.Registrar != nil || r.RDAPURL != nil {
		t.Errorf("unexpected fields: %+v", r)
	}
}

func TestWhoisFallbackForTLDWithoutRDAP(t *testing.T) {
	reg := newRegistry(t)
	c := reg.checker(Config{})

	r := c.Check(context.Background(), "taken.eu", Options{IncludeRaw: true})
	if r.Status != StatusRegistered || r.Method != MethodWHOIS || r.IsAvailable() {
		t.Fatalf("got %+v", r)
	}
	if str(r.WhoisServer) != "whois.eu" || str(r.Message) != "Domain is registered (WHOIS)" || r.Error != nil {
		t.Errorf("got %+v", r)
	}
	// The patterns are those of the earlier version, quirks included
	// ("Name servers:" header read as a name server "s:").
	if str(r.Registrar) != "Name: Example Registrar" || strings.Join(r.Nameservers, ",") != "s:" {
		t.Errorf("registrar %q nameservers %v", str(r.Registrar), r.Nameservers)
	}
	var raw map[string]string
	if err := json.Unmarshal(r.Raw, &raw); err != nil || !strings.Contains(raw["whois_text"], "Domain: taken.eu") {
		t.Errorf("raw = %s", r.Raw)
	}

	r = c.Check(context.Background(), "free.eu", Options{})
	if r.Status != StatusAvailable || r.Method != MethodWHOIS || str(r.Message) != "No WHOIS match — domain appears available" {
		t.Fatalf("got %+v", r)
	}

	r = c.Check(context.Background(), "odd.eu", Options{})
	if r.Status != StatusUnknown || r.Available != nil ||
		str(r.Error) != "WHOIS response could not be classified as free or taken" {
		t.Fatalf("got %+v", r)
	}

	// No WHOIS server listed by IANA.
	r = c.Check(context.Background(), "name.zz", Options{})
	if r.Status != StatusUnknown || str(r.Message) != "No WHOIS server listed by IANA for TLD .zz" {
		t.Fatalf("got %+v", r)
	}
}

func TestPlainHTTPServiceIsListedButUsesWhois(t *testing.T) {
	reg := newRegistry(t)
	reg.whois["whois.iana.org"] = func(string) string { return "whois: whois.eu\n" }
	c := reg.checker(Config{})
	r := c.Check(context.Background(), "name.plain", Options{})
	if r.Method != MethodWHOIS {
		t.Errorf("method = %s, want whois", r.Method)
	}
	tlds := strings.Join(c.SupportedTLDs(context.Background()), ",")
	for _, want := range []string{"com", "plain", "de", "io"} {
		if !strings.Contains(","+tlds+",", ","+want+",") {
			t.Errorf("SupportedTLDs lacks %q: %s", want, tlds)
		}
	}
	if !c.HasRDAP(context.Background(), "com") || c.HasRDAP(context.Background(), "plain") || !c.HasRDAP(context.Background(), "de") {
		t.Error("HasRDAP wrong")
	}
}

func TestRDAPFailures(t *testing.T) {
	reg := newRegistry(t)
	// WHOIS has no clear answer for .com here, so the RDAP failure stays.
	reg.whois["whois.iana.org"] = func(string) string { return "" }
	c := reg.checker(Config{})

	r := c.Check(context.Background(), "ratelimited.com", Options{})
	if r.Status != StatusError || str(r.Message) != "RDAP rate limit exceeded — try again later" ||
		!strings.HasSuffix(str(r.Error), "returned a 429 error, the resource has been rate limited") {
		t.Errorf("rate limited: %+v", r)
	}
	r = c.Check(context.Background(), "broken.com", Options{})
	if r.Status != StatusError || str(r.Message) != "RDAP query failed" ||
		!strings.HasSuffix(str(r.Error), "returned a non-200 status code of 502") {
		t.Errorf("broken: %+v", r)
	}
	r = c.Check(context.Background(), "notdomain.com", Options{})
	if r.Status != StatusError || !strings.Contains(str(r.Error), `Expected response type of "domain"`) {
		t.Errorf("not a domain: %+v", r)
	}

	// Errors are not cached.
	before := reg.hits.Load()
	c.Check(context.Background(), "broken.com", Options{})
	if reg.hits.Load() == before {
		t.Error("an error was served from the cache")
	}
}

func TestRDAPErrorFallsBackToClearWhoisAnswer(t *testing.T) {
	reg := newRegistry(t)
	reg.whois["whois.iana.org"] = func(string) string { return "whois: whois.eu\n" }
	r := reg.checker(Config{}).Check(context.Background(), "ratelimited.com", Options{})
	if r.Method != MethodWHOIS || r.Status != StatusAvailable {
		t.Errorf("got %+v", r)
	}
}

func TestNoWhoisFallback(t *testing.T) {
	reg := newRegistry(t)
	r := reg.checker(Config{NoWhoisFallback: true}).Check(context.Background(), "taken.eu", Options{})
	if r.Status != StatusUnsupported || r.Method != MethodRDAP {
		t.Errorf("got %+v", r)
	}
	if len(reg.asked) != 0 {
		t.Errorf("WHOIS asked: %v", reg.asked)
	}
}

func TestInvalid(t *testing.T) {
	reg := newRegistry(t)
	r := reg.checker(Config{}).Check(context.Background(), "  not-a-domain ", Options{IncludeRaw: true})
	if r.Status != StatusInvalid || r.Method != MethodNone || r.Available != nil || r.Domain != "not-a-domain" {
		t.Fatalf("got %+v", r)
	}
	want := "Domain must include a name and TLD (e.g. example.com)"
	if str(r.Message) != want || str(r.Error) != want {
		t.Errorf("message %q error %q", str(r.Message), str(r.Error))
	}
	b, _ := json.Marshal(r)
	for _, want := range []string{`"tld":null`, `"nameservers":[]`, `"status_codes":[]`, `"raw":null`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("JSON lacks %s: %s", want, b)
		}
	}
	if reg.hits.Load() != 0 {
		t.Error("invalid input reached the registry")
	}
}

func TestResultJSONOrder(t *testing.T) {
	b, _ := json.Marshal(Result{Domain: "x", Status: StatusInvalid, Method: MethodNone})
	want := `{"domain":"x","status":"invalid","method":"none","available":null,"tld":null,"unicode_domain":null,` +
		`"registrar":null,"registrant":null,"nameservers":null,"status_codes":null,"created":null,"updated":null,` +
		`"expires":null,"rdap_url":null,"whois_server":null,"message":null,"error":null,"checked_at":null}`
	if string(b) != want {
		t.Errorf("JSON =\n%s\nwant\n%s", b, want)
	}
}

func TestCache(t *testing.T) {
	reg := newRegistry(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	c := reg.checker(Config{Now: clock})
	ctx := context.Background()

	a := c.Check(ctx, "taken.com", Options{})
	hits := reg.hits.Load()
	b := c.Check(ctx, "TAKEN.com", Options{})
	if reg.hits.Load() != hits {
		t.Error("second check was not served from the cache")
	}
	if a.Status != b.Status || a.Domain != b.Domain || str(a.CheckedAt) != str(b.CheckedAt) {
		t.Errorf("cached result differs: %+v vs %+v", a, b)
	}
	// Raw comes from the cache too.
	if r := c.Check(ctx, "taken.com", Options{IncludeRaw: true}); len(r.Raw) < 10 || reg.hits.Load() != hits {
		t.Errorf("raw from cache: %s", r.Raw)
	}

	c.Check(ctx, "taken.com", Options{NoCache: true})
	if reg.hits.Load() == hits {
		t.Error("NoCache used the cache")
	}
	hits = reg.hits.Load()

	mu.Lock()
	now = now.Add(5*time.Minute + time.Second)
	mu.Unlock()
	c.Check(ctx, "taken.com", Options{})
	if reg.hits.Load() == hits {
		t.Error("expired entry was used")
	}
	hits = reg.hits.Load()

	c.ClearCache()
	c.Check(ctx, "taken.com", Options{})
	if reg.hits.Load() == hits {
		t.Error("ClearCache kept the entry")
	}
}

func TestCacheSize(t *testing.T) {
	c := newCache(time.Minute, 2, time.Now)
	c.put("a", Result{Domain: "a"})
	c.put("b", Result{Domain: "b"})
	c.put("c", Result{Domain: "c"})
	if _, ok := c.get("a"); ok {
		t.Error("oldest entry kept")
	}
	if _, ok := c.get("c"); !ok {
		t.Error("newest entry dropped")
	}
}

func TestCheckManyKeepsOrder(t *testing.T) {
	reg := newRegistry(t)
	in := []string{"taken.com", "free.com", "not-a-domain", "taken.eu", "free.com"}
	got := reg.checker(Config{Workers: 2}).CheckMany(context.Background(), in, Options{NoCache: true})
	want := []Status{StatusRegistered, StatusAvailable, StatusInvalid, StatusRegistered, StatusAvailable}
	if len(got) != len(want) {
		t.Fatalf("%d results", len(got))
	}
	for i := range want {
		if got[i].Status != want[i] {
			t.Errorf("result %d (%s) = %s, want %s", i, in[i], got[i].Status, want[i])
		}
	}
}

func TestBootstrapFailureFallsBackToWhois(t *testing.T) {
	reg := newRegistry(t)
	reg.whois["whois.iana.org"] = func(string) string { return "whois: whois.eu\n" }
	c := reg.checker(Config{})
	c.boot.url = reg.srv.URL + "/missing.json"
	r := c.Check(context.Background(), "taken.com", Options{})
	if r.Method != MethodWHOIS {
		t.Errorf("got %+v", r)
	}
	// Overrides are still listed.
	if tlds := c.SupportedTLDs(context.Background()); len(tlds) != len(Overrides) {
		t.Errorf("SupportedTLDs without bootstrap = %v", tlds)
	}
}

func TestIsoTime(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"2020-01-02T03:04:05Z", "2020-01-02T03:04:05+00:00"},
		{"2020-01-02T03:04:05.123Z", "2020-01-02T03:04:05.123000+00:00"},
		{"2020-01-02T03:04:05-05:00", "2020-01-02T03:04:05-05:00"},
		{"2020-01-02T03:04:05", "2020-01-02T03:04:05+00:00"},
		{"2020-01-02", "2020-01-02T00:00:00+00:00"},
		{"not a date", "not a date"},
	}
	for _, tt := range tests {
		if got := str(parseRDAPTime(tt.in).iso()); got != tt.want {
			t.Errorf("%q -> %q, want %q", tt.in, got, tt.want)
		}
	}
}
