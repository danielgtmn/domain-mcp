// Package check finds out whether domain names are registered.
//
// It asks the registry's RDAP service first (RFC 9083, found through the
// IANA bootstrap list plus a few overrides) and falls back to WHOIS
// (port 43, server found through whois.iana.org) when a TLD has no RDAP
// service or RDAP fails. Answers are cached in memory for a few minutes.
//
//	c := check.New(check.Config{})
//	r := c.Check(ctx, "example.com", check.Options{})
//	fmt.Println(r.Status) // registered
//
// "Available" means no registration record was found. It is a strong
// signal, not a purchase guarantee: premium and reserved names may still
// be refused by the registry.
package check

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Version is sent in the User-Agent of RDAP requests.
var Version = "dev"

var userAgent = "domain-mcp/" + Version

// Config configures a Checker. The zero value is ready to use.
type Config struct {
	// CacheTTL is how long an answer is reused; 0 means 5 minutes,
	// a negative value turns the cache off.
	CacheTTL time.Duration
	// CacheSize is the maximum number of cached names; 0 means 2048.
	CacheSize int
	// NoWhoisFallback turns the WHOIS fallback off.
	NoWhoisFallback bool
	// Workers bounds parallel lookups in CheckMany; 0 means 8.
	Workers int
	// HTTPClient is used for RDAP; nil means a client with a 10 s timeout.
	HTTPClient *http.Client
	// BootstrapURL replaces IANABootstrapURL (tests).
	BootstrapURL string
	// Now is the clock (tests); nil means time.Now.
	Now func() time.Time

	// dial replaces the WHOIS connection (tests).
	dial whoisDialer
}

// Options apply to one check.
type Options struct {
	// IncludeRaw fills Result.Raw with the registry's answer.
	IncludeRaw bool
	// NoCache skips the cache for reading and writing.
	NoCache bool
}

// Checker checks domain names. It is safe for concurrent use.
type Checker struct {
	cfg   Config
	http  *http.Client
	boot  *bootstrap
	cache *cache
	dial  whoisDialer
}

// New returns a Checker. Nothing is fetched until the first check.
func New(cfg Config) *Checker {
	if cfg.CacheTTL == 0 {
		cfg.CacheTTL = 5 * time.Minute
	}
	if cfg.CacheSize <= 0 {
		cfg.CacheSize = 2048
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 8
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.BootstrapURL == "" {
		cfg.BootstrapURL = IANABootstrapURL
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	dial := cfg.dial
	if dial == nil {
		dial = dialWhois
	}
	return &Checker{
		cfg:   cfg,
		http:  client,
		boot:  &bootstrap{url: cfg.BootstrapURL, client: client, now: cfg.Now},
		cache: newCache(cfg.CacheTTL, cfg.CacheSize, cfg.Now),
		dial:  dial,
	}
}

// ClearCache forgets all cached answers.
func (c *Checker) ClearCache() { c.cache.clear() }

// Check looks up one domain name. It never fails: problems are reported
// in the result's Status, Message and Error.
func (c *Checker) Check(ctx context.Context, domain string, opt Options) Result {
	name, err := Normalize(domain)
	if err != nil {
		msg := err.Error()
		return c.public(Result{
			Domain: strings.TrimSpace(domain), Status: StatusInvalid, Method: MethodNone,
			Nameservers: []string{}, StatusCodes: []string{},
			Message: ptr(msg), Error: ptr(msg), CheckedAt: nowISO(c.cfg.Now()),
		}, opt)
	}

	if !opt.NoCache {
		if r, ok := c.cache.get(name.ASCII); ok {
			return c.public(r, opt)
		}
	}

	r := c.checkRDAP(ctx, name)
	if !c.cfg.NoWhoisFallback && (r.Status == StatusUnsupported || r.Status == StatusError) {
		w := c.checkWhois(ctx, name)
		// A clear WHOIS answer beats an RDAP failure.
		if w.Status == StatusAvailable || w.Status == StatusRegistered || r.Status == StatusUnsupported {
			r = w
		}
	}

	if !opt.NoCache && r.Status != StatusError && r.Status != StatusInvalid {
		c.cache.put(name.ASCII, r)
	}
	return c.public(r, opt)
}

// public shapes a result for the caller: raw only when asked for (JSON
// null when there is none).
func (c *Checker) public(r Result, opt Options) Result {
	raw := r.raw
	r = r.withoutRaw()
	if opt.IncludeRaw {
		if raw == nil {
			raw = json.RawMessage("null")
		}
		r.Raw = raw
	}
	return r
}

// CheckMany checks several names in parallel and returns the results in
// input order.
func (c *Checker) CheckMany(ctx context.Context, domains []string, opt Options) []Result {
	out := make([]Result, len(domains))
	sem := make(chan struct{}, c.cfg.Workers)
	var wg sync.WaitGroup
	for i, d := range domains {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			defer func() {
				if p := recover(); p != nil {
					out[i] = Result{
						Domain: d, Status: StatusError, Method: MethodNone,
						Nameservers: []string{}, StatusCodes: []string{},
						Message:   ptr("Unexpected error during bulk check"),
						Error:     ptr("internal error"),
						CheckedAt: nowISO(c.cfg.Now()),
					}
				}
			}()
			out[i] = c.Check(ctx, d, opt)
		}()
	}
	wg.Wait()
	return out
}

// SupportedTLDs returns the TLDs with a known RDAP service (the IANA list
// and the overrides), sorted. If the IANA list cannot be fetched, only the
// overrides are returned. Other TLDs may still work through WHOIS.
func (c *Checker) SupportedTLDs(ctx context.Context) []string {
	_ = c.boot.load(ctx)
	return c.boot.tlds()
}

// HasRDAP reports whether the TLD has a known RDAP service.
func (c *Checker) HasRDAP(ctx context.Context, tld string) bool {
	if err := c.boot.load(ctx); err != nil {
		_, ok := Overrides[tld]
		return ok
	}
	_, err := c.boot.endpoint(Name{TLD: tld, Labels: []string{tld}})
	return err == nil
}

// Endpoints returns the IANA list (TLD to RDAP base URL), for tools that
// document the supported TLDs. Overrides are separate (Overrides).
func (c *Checker) Endpoints(ctx context.Context) (iana map[string]string, description, version string, err error) {
	if err := c.boot.load(ctx); err != nil {
		return nil, "", "", err
	}
	c.boot.mu.Lock()
	description, version = c.boot.Description, c.boot.Version
	c.boot.mu.Unlock()
	return c.boot.ianaEndpoints(), description, version, nil
}

func (c *Checker) base(name Name) Result {
	return Result{
		Domain: name.ASCII, UnicodeDomain: ptr(name.Unicode), TLD: ptr(name.TLD),
		Nameservers: []string{}, StatusCodes: []string{},
	}
}

func (c *Checker) checkRDAP(ctx context.Context, name Name) Result {
	r := c.base(name)
	r.Method = MethodRDAP
	fail := func(status Status, msg, detail string) Result {
		r.Status, r.Message, r.Error, r.CheckedAt = status, ptr(msg), ptr(detail), nowISO(c.cfg.Now())
		return r
	}

	if err := c.boot.load(ctx); err != nil {
		return fail(StatusError, "RDAP query failed", err.Error())
	}
	base, err := c.boot.endpoint(name)
	if err != nil {
		return fail(StatusUnsupported, err.Error(), err.Error())
	}
	data, err := rdapDomain(ctx, c.http, base, name)
	if err != nil {
		var re *rdapError
		if errors.As(err, &re) {
			switch re.kind {
			case rdapNotFound:
				r.Status, r.Available = StatusAvailable, ptr(true)
				r.Message = ptr("No RDAP record found — domain appears available")
				r.CheckedAt = nowISO(c.cfg.Now())
				return r
			case rdapRateLimited:
				return fail(StatusError, "RDAP rate limit exceeded — try again later", re.msg)
			}
		}
		return fail(StatusError, "RDAP query failed", err.Error())
	}

	ns := make([]string, 0, len(data.Nameservers))
	for _, n := range data.Nameservers {
		ns = append(ns, toLowerTrimDot(n))
	}
	r.Status, r.Available = StatusRegistered, ptr(false)
	r.Registrar = data.entityName("registrar")
	r.Registrant = data.entityName("registrant")
	r.Nameservers = ns
	r.StatusCodes = append([]string{}, data.Status...)
	r.Created = data.RegistrationDate.iso()
	r.Updated = data.LastChangedDate.iso()
	r.Expires = data.ExpirationDate.iso()
	r.RDAPURL = ptr(data.URL)
	r.WhoisServer = ptr(data.WhoisServer)
	r.Message = ptr("Domain is registered (RDAP)")
	r.CheckedAt = nowISO(c.cfg.Now())
	r.raw, _ = json.Marshal(data)
	return r
}

func (c *Checker) checkWhois(ctx context.Context, name Name) Result {
	w := lookupWhois(ctx, c.dial, name.ASCII, name.TLD)
	r := c.base(name)
	r.Method = MethodWHOIS
	switch {
	case w.available != nil && *w.available:
		r.Status, r.Available, r.Message = StatusAvailable, ptr(true), ptr("No WHOIS match — domain appears available")
	case w.available != nil:
		r.Status, r.Available, r.Message = StatusRegistered, ptr(false), ptr("Domain is registered (WHOIS)")
	default:
		r.Status = StatusUnknown
		msg := w.message
		if msg == "" {
			msg = "Could not determine availability via WHOIS"
		}
		r.Message = ptr(msg)
		r.Error = strOrNil(w.message)
	}
	r.Registrar = strOrNil(w.registrar)
	if w.nameservers != nil {
		r.Nameservers = w.nameservers
	}
	r.Created, r.Updated, r.Expires = strOrNil(w.created), strOrNil(w.updated), strOrNil(w.expires)
	r.WhoisServer = strOrNil(w.server)
	r.CheckedAt = nowISO(c.cfg.Now())
	if w.text != "" {
		r.raw, _ = json.Marshal(map[string]string{"whois_text": firstRunes(w.text, 8000)})
	}
	return r
}

func toLowerTrimDot(s string) string {
	return strings.ToLower(strings.TrimRight(s, "."))
}
