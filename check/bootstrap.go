package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// IANABootstrapURL is the IANA list of RDAP services per TLD (RFC 9224).
const IANABootstrapURL = "https://data.iana.org/rdap/dns.json"

// bootstrapMaxAge is how long the IANA list is used before it is fetched
// again.
const bootstrapMaxAge = 24 * time.Hour

// Overrides are RDAP services for TLDs that IANA does not list (or lists
// wrongly). They take precedence over the IANA list. Taken from the
// community list the earlier version used (whoisit 4.0.4,
// whoisit/overrides.py, updated 2026-01-05).
var Overrides = map[string]string{
	"ac": "https://rdap.identitydigital.services/rdap/",
	"ag": "https://rdap.identitydigital.services/rdap/",
	"bh": "https://rdap.centralnic.com/bh/",
	"bz": "https://rdap.identitydigital.services/rdap/",
	"ch": "https://rdap.nic.ch/",
	"co": "https://rdap.registry.co/co/",
	"de": "https://rdap.denic.de/",
	"gl": "https://rdap.centralnic.com/gl/",
	"io": "https://rdap.identitydigital.services/rdap/",
	"lc": "https://rdap.identitydigital.services/rdap/",
	"li": "https://rdap.nic.li/",
	"me": "https://rdap.identitydigital.services/rdap/",
	"mn": "https://rdap.identitydigital.services/rdap/",
	"my": "https://rdap.mynic.my/rdap/",
	"pr": "https://rdap.identitydigital.services/rdap/",
	"sc": "https://rdap.identitydigital.services/rdap/",
	"sh": "https://rdap.identitydigital.services/rdap/",
	"us": "https://rdap.nic.us/",
	"vc": "https://rdap.identitydigital.services/rdap/",
}

// rirByHost names the regional registries by the host of their RDAP
// service, for the "rir" fields of the raw answer.
var rirByHost = map[string]string{
	"rdap.nic.fr":          "afnic",
	"rdap.afrinic.net":     "afrinic",
	"rdap.arin.net":        "arin",
	"rdap.apnic.net":       "apnic",
	"jpnic.rdap.apnic.net": "jpnic",
	"idnic.rdap.apnic.net": "idnic",
	"krnic.rdap.apnic.net": "krnic",
	"rdap.lacnic.net":      "lacnic",
	"rdap.registro.br":     "registro.br",
	"rdap.db.ripe.net":     "ripe",
	"twnic.rdap.apnic.net": "twnic",
}

// bootstrap holds the IANA list, fetched on first use and again after a day.
type bootstrap struct {
	url    string
	client *http.Client
	now    func() time.Time

	mu      sync.Mutex
	fetched time.Time
	dns     map[string][]string // TLD -> https base URLs
	// listed are all TLDs of the IANA file, also those with only a plain
	// HTTP service (not used for lookups; they go to WHOIS).
	listed map[string]bool
	// Description and Version of the IANA file, for the TLD list page.
	Description, Version string
}

// errNoEndpoint: the TLD has no RDAP service.
type errNoEndpoint struct{ tld string }

func (e errNoEndpoint) Error() string {
	return fmt.Sprintf("TLD %q has no known RDAP service", e.tld)
}

// load fetches the IANA list unless a fresh one is there.
func (b *bootstrap) load(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.dns != nil && b.now().Sub(b.fetched) < bootstrapMaxAge {
		return nil
	}
	dns, listed, desc, ver, err := fetchBootstrap(ctx, b.client, b.url)
	if err != nil {
		if b.dns != nil {
			// Keep the old list rather than failing every check.
			return nil
		}
		return err
	}
	b.dns, b.listed, b.Description, b.Version, b.fetched = dns, listed, desc, ver, b.now()
	return nil
}

func fetchBootstrap(ctx context.Context, client *http.Client, url string) (dns map[string][]string, listed map[string]bool, desc, ver string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, nil, "", "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, "", "", fmt.Errorf("fetching the RDAP bootstrap: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, "", "", fmt.Errorf("fetching the RDAP bootstrap: status %d", resp.StatusCode)
	}
	var doc struct {
		Description string               `json:"description"`
		Version     string               `json:"version"`
		Services    [][2]json.RawMessage `json:"services"`
	}
	if err := json.NewDecoder(limitBody(resp.Body)).Decode(&doc); err != nil {
		return nil, nil, "", "", fmt.Errorf("reading the RDAP bootstrap: %w", err)
	}
	dns, listed = map[string][]string{}, map[string]bool{}
	for _, svc := range doc.Services {
		var tlds, urls []string
		if json.Unmarshal(svc[0], &tlds) != nil || json.Unmarshal(svc[1], &urls) != nil {
			continue
		}
		for _, t := range tlds {
			listed[strings.ToLower(strings.TrimSpace(t))] = true
		}
		var https []string
		for _, u := range urls {
			// RDAP must be HTTPS (RFC 7481); plain HTTP entries are skipped.
			if strings.HasPrefix(strings.ToLower(u), "https://") {
				https = append(https, u)
			}
		}
		if len(https) == 0 {
			continue
		}
		for _, t := range tlds {
			dns[strings.ToLower(strings.TrimSpace(t))] = https
		}
	}
	return dns, listed, doc.Description, doc.Version, nil
}

// endpoint returns the RDAP base URL for a domain: an override first,
// then the IANA list, trying the last two labels before the TLD.
func (b *bootstrap) endpoint(name Name) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	lookup := func(key string) (string, bool) {
		if u, ok := Overrides[key]; ok {
			return u, true
		}
		if us := b.dns[key]; len(us) > 0 {
			return us[0], true
		}
		return "", false
	}
	if n := len(name.Labels); n >= 2 {
		if u, ok := lookup(name.Labels[n-2] + "." + name.Labels[n-1]); ok {
			return u, nil
		}
	}
	if u, ok := lookup(name.TLD); ok {
		return u, nil
	}
	return "", errNoEndpoint{tld: name.TLD}
}

// tlds returns the TLDs of the IANA file and the overrides, sorted.
func (b *bootstrap) tlds() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	set := map[string]bool{}
	for t := range b.listed {
		set[t] = true
	}
	for t := range Overrides {
		set[t] = true
	}
	out := make([]string, 0, len(set))
	for t := range set {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// ianaEndpoints returns a copy of the IANA list (TLD -> first base URL).
func (b *bootstrap) ianaEndpoints() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]string, len(b.dns))
	for t, us := range b.dns {
		out[t] = us[0]
	}
	return out
}
