package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// maxBody bounds every answer read from the network.
const maxBody = 4 << 20

func limitBody(r io.Reader) io.Reader { return io.LimitReader(r, maxBody) }

// rdapError is a failed RDAP query. Kind decides the status of the result.
type rdapError struct {
	kind rdapErrorKind
	msg  string
}

type rdapErrorKind int

const (
	rdapFailed      rdapErrorKind = iota // network, server error, broken answer
	rdapNotFound                         // 404: no such domain
	rdapRateLimited                      // 429
)

func (e *rdapError) Error() string { return e.msg }

// rdapGet fetches one RDAP document. Status codes map to errors with the
// wording the earlier version reported.
func rdapGet(ctx context.Context, client *http.Client, u string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, &rdapError{kind: rdapFailed, msg: fmt.Sprintf("Failed to make a GET request to %s: %v", u, err)}
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/rdap+json, application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, &rdapError{kind: rdapFailed, msg: fmt.Sprintf("Failed to make a GET request to %s: %v", u, unwrapURLError(err))}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(limitBody(resp.Body))
	if err != nil {
		return nil, &rdapError{kind: rdapFailed, msg: fmt.Sprintf("Failed to make a GET request to %s: %v", u, err)}
	}
	prefix := "RDAP GET request to " + u + " returned a "
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, &rdapError{kind: rdapFailed, msg: prefix + "401 error, unauthorized"}
	case http.StatusForbidden:
		return nil, &rdapError{kind: rdapFailed, msg: prefix + "403 error, forbidden"}
	case http.StatusNotFound:
		return nil, &rdapError{kind: rdapNotFound, msg: prefix + "404 error, the resource does not exist"}
	case http.StatusUnprocessableEntity:
		return nil, &rdapError{kind: rdapFailed, msg: prefix + "422 error, the request was unprocessable"}
	case http.StatusTooManyRequests:
		return nil, &rdapError{kind: rdapRateLimited, msg: prefix + "429 error, the resource has been rate limited"}
	case http.StatusInternalServerError:
		return nil, &rdapError{kind: rdapFailed, msg: prefix + "500 error, the resource returned a remote server error"}
	default:
		return nil, &rdapError{kind: rdapFailed, msg: fmt.Sprintf("%snon-200 status code of %d", prefix, resp.StatusCode)}
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil || doc == nil {
		if err == nil {
			err = errors.New("not a JSON object")
		}
		return nil, &rdapError{kind: rdapFailed, msg: fmt.Sprintf("Failed to parse RDAP Query response as JSON: %v", err)}
	}
	return doc, nil
}

func unwrapURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// rdapURL joins a base URL and the domain like RFC 9224 says.
func rdapURL(base, domain string) string {
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	return base + "domain/" + domain
}

// rdapDomain queries the registry and, when it points to a registrar's
// RDAP service ("related" or "registration" link), that one too, and
// lays its answer over the registry's. A failing second query is ignored.
func rdapDomain(ctx context.Context, client *http.Client, base string, name Name) (*rdapData, error) {
	doc, err := rdapGet(ctx, client, rdapURL(base, name.ASCII))
	if err != nil {
		return nil, err
	}
	if rel := relatedLink(doc); rel != "" {
		if more, err := rdapGet(ctx, client, rel); err == nil && len(more) > 0 {
			mergeRDAP(doc, more)
		}
	}
	return parseDomain(doc)
}

func relatedLink(doc map[string]any) string {
	for _, l := range asList(doc["links"]) {
		link := asMap(l)
		rel := asString(link["rel"])
		if rel != "related" && rel != "registration" {
			continue
		}
		href := asString(link["href"])
		if href != "" && !strings.HasPrefix(asString(link["type"]), "text/html") {
			return href
		}
	}
	return ""
}

// mergeRDAP lays b over a: objects merge, events merge by action,
// notices and remarks by title, other values replace when not empty.
func mergeRDAP(a, b map[string]any) {
	for k, v := range b {
		if am, ok := a[k].(map[string]any); ok {
			if bm, ok := v.(map[string]any); ok {
				mergeRDAP(am, bm)
				continue
			}
		}
		if bl, ok := v.([]any); ok && (k == "events" || k == "notices" || k == "remarks") {
			key := "title"
			if k == "events" {
				key = "eventAction"
			}
			a[k] = mergeLists(asList(a[k]), bl, key)
			continue
		}
		if truthy(v) {
			a[k] = v
		}
	}
}

func mergeLists(a, b []any, key string) []any {
	var order []string
	byKey := map[string]any{}
	index := func(list []any, merge bool) {
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			kv, ok := m[key]
			if !ok {
				continue
			}
			ks := fmt.Sprint(kv)
			old, seen := byKey[ks]
			if !seen {
				order = append(order, ks)
				byKey[ks] = m
				continue
			}
			if !merge {
				byKey[ks] = m
				continue
			}
			if om, ok := old.(map[string]any); ok {
				mergeRDAP(om, m)
			} else if truthy(m) {
				byKey[ks] = m
			}
		}
	}
	index(a, false)
	index(b, true)
	out := make([]any, 0, len(order))
	for _, k := range order {
		out = append(out, byKey[k])
	}
	return out
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

// rdapData is the summary of an RDAP domain answer. Its JSON form is
// what "raw" shows for RDAP answers.
type rdapData struct {
	Handle            string               `json:"handle"`
	ParentHandle      string               `json:"parent_handle"`
	Name              string               `json:"name"`
	WhoisServer       string               `json:"whois_server"`
	Type              string               `json:"type"`
	TermsOfServiceURL string               `json:"terms_of_service_url"`
	CopyrightNotice   string               `json:"copyright_notice"`
	Description       []any                `json:"description"`
	LastChangedDate   *rdapTime            `json:"last_changed_date"`
	RegistrationDate  *rdapTime            `json:"registration_date"`
	ExpirationDate    *rdapTime            `json:"expiration_date"`
	URL               string               `json:"url"`
	RIR               string               `json:"rir"`
	Entities          map[string][]rdapEnt `json:"entities"`
	UnicodeName       string               `json:"unicode_name"`
	Nameservers       []string             `json:"nameservers"`
	Status            []string             `json:"status"`
	DNSSEC            bool                 `json:"dnssec"`
}

type rdapEnt struct {
	Handle      string `json:"handle,omitempty"`
	URL         string `json:"url,omitempty"`
	Type        string `json:"type,omitempty"`
	WhoisServer string `json:"whois_server,omitempty"`
	RIR         string `json:"rir,omitempty"`
	// Name, Email and Tel are nil when the vCard has no such field, ""
	// when it has an empty one.
	Name    *string   `json:"name,omitempty"`
	Email   *string   `json:"email,omitempty"`
	Tel     *string   `json:"tel,omitempty"`
	Address *vcardAdr `json:"address,omitempty"`
}

type vcardAdr struct {
	POBox         string `json:"po_box"`
	ExtAddress    string `json:"ext_address"`
	StreetAddress string `json:"street_address"`
	Locality      string `json:"locality"`
	Region        string `json:"region"`
	PostalCode    string `json:"postal_code"`
	Country       string `json:"country"`
}

// rdapTime is an event date; it remembers whether the registry gave a zone.
type rdapTime struct {
	t       time.Time
	hasZone bool
	raw     string // unparseable dates are passed through as text
}

func (t *rdapTime) String() string {
	if t.raw != "" {
		return t.raw
	}
	return isoTime(t.t, t.hasZone)
}

// iso is the date for the result fields: dates without a zone count as UTC.
func (t *rdapTime) iso() *string {
	if t == nil {
		return nil
	}
	if t.raw != "" {
		return ptr(t.raw)
	}
	return ptr(isoTime(t.t, true))
}

func (t *rdapTime) MarshalJSON() ([]byte, error) { return json.Marshal(t.String()) }

var dateLayouts = []struct {
	layout  string
	hasZone bool
}{
	{time.RFC3339Nano, true},
	{"2006-01-02T15:04:05.999999999Z0700", true},
	{"2006-01-02T15:04:05.999999999", false},
	{"2006-01-02 15:04:05.999999999Z07:00", true},
	{"2006-01-02 15:04:05.999999999", false},
	{"2006-01-02", false},
}

func parseRDAPTime(s string) *rdapTime {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, l := range dateLayouts {
		if t, err := time.Parse(l.layout, s); err == nil {
			if !l.hasZone {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
			}
			// Python keeps microseconds only.
			t = t.Truncate(time.Microsecond)
			return &rdapTime{t: t, hasZone: l.hasZone}
		}
	}
	return &rdapTime{raw: s}
}

// parseDomain summarises an RDAP domain object.
func parseDomain(doc map[string]any) (*rdapData, error) {
	d := &rdapData{Entities: map[string][]rdapEnt{}, Description: []any{}, Nameservers: []string{}, Status: []string{}}

	d.Handle = strings.ToUpper(clean(doc["handle"]))
	if d.Handle == "" {
		for _, e := range asList(doc["entities"]) {
			if h := clean(asMap(e)["handle"]); h != "" {
				d.Handle = strings.ToUpper(h)
				break
			}
		}
	}
	d.ParentHandle = strings.ToUpper(clean(doc["parentHandle"]))
	d.WhoisServer = clean(doc["port43"])
	d.Type = clean(doc["objectClassName"])

	for _, n := range asList(doc["notices"]) {
		nm := asMap(n)
		title := strings.ToLower(clean(nm["title"]))
		if s, ok := n.(string); ok {
			title = s
		}
		switch title {
		case "terms of service", "terms of use", "terms and conditions":
			if links := asList(nm["links"]); len(links) > 0 {
				d.TermsOfServiceURL = clean(asMap(links[0])["href"])
			}
		case "copyright notice":
			if desc := asList(nm["description"]); len(desc) > 0 {
				d.CopyrightNotice = clean(desc[0])
			}
		}
	}

	remarks := asList(doc["remarks"])
	for _, r := range remarks {
		rm := asMap(r)
		desc := asList(rm["description"])
		if len(desc) == 0 {
			continue
		}
		if len(remarks) == 1 || strings.ToLower(clean(rm["title"])) == "description" {
			d.Description = desc
		}
	}

	for _, e := range asList(doc["events"]) {
		em := asMap(e)
		date := asString(em["eventDate"])
		if date == "" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(asString(em["eventAction"]))) {
		case "last changed":
			d.LastChangedDate = parseRDAPTime(date)
		case "registration":
			d.RegistrationDate = parseRDAPTime(date)
		case "expiration":
			d.ExpirationDate = parseRDAPTime(date)
		}
	}

	for _, l := range asList(doc["links"]) {
		lm := asMap(l)
		if strings.ToLower(strings.TrimSpace(asString(lm["rel"]))) == "self" {
			d.URL = clean(lm["href"])
		}
	}
	d.RIR = rirOf(d.URL)

	extractEntities(d, asList(doc["entities"]))

	if d.Type != "domain" {
		return nil, &rdapError{kind: rdapFailed, msg: fmt.Sprintf(
			`Expected response type of "domain", got reply data of type %q instead`, d.Type)}
	}
	d.Name = clean(doc["ldhName"])
	d.UnicodeName = clean(doc["unicodeName"])
	for _, ns := range asList(doc["nameservers"]) {
		nm := asMap(ns)
		if asString(nm["objectClassName"]) != "nameserver" {
			continue
		}
		if n := clean(nm["ldhName"]); n != "" {
			d.Nameservers = append(d.Nameservers, n)
		}
	}
	for _, s := range asList(doc["status"]) {
		d.Status = append(d.Status, clean(s))
	}
	if sd := asMap(doc["secureDNS"]); truthy(sd["delegationSigned"]) {
		d.DNSSEC = true
	}
	return d, nil
}

func rirOf(u string) string {
	if u == "" {
		return ""
	}
	pu, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return rirByHost[pu.Host]
}

// extractEntities collects entities per role, nested ones included.
func extractEntities(d *rdapData, list []any) {
	for _, e := range list {
		em, ok := e.(map[string]any)
		if !ok {
			continue
		}
		ent := rdapEnt{Handle: strings.ToUpper(clean(em["handle"]))}
		for _, l := range asList(em["links"]) {
			lm := asMap(l)
			if strings.ToLower(strings.TrimSpace(asString(lm["rel"]))) == "self" {
				ent.URL = clean(lm["href"])
			}
		}
		if ent.URL == "" {
			ent.URL = asString(em["url"])
		}
		ent.RIR = rirOf(ent.URL)
		ent.Type = clean(em["objectClassName"])
		ent.WhoisServer = clean(em["port43"])
		parseVCard(&ent, em["vcardArray"])
		for _, r := range asList(em["roles"]) {
			role := strings.ToLower(asString(r))
			if entEqual(ent, rdapEnt{}) {
				continue
			}
			dup := false
			for _, have := range d.Entities[role] {
				if entEqual(have, ent) {
					dup = true
					break
				}
			}
			if !dup {
				d.Entities[role] = append(d.Entities[role], ent)
			}
		}
		if sub := asList(em["entities"]); len(sub) > 0 {
			extractEntities(d, sub)
		}
	}
}

func entEqual(a, b rdapEnt) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// parseVCard takes name (fn or org, the later one wins), e-mail, phone and
// address from a jCard (RFC 7095).
func parseVCard(ent *rdapEnt, v any) {
	card := asList(v)
	if len(card) != 2 || asString(card[0]) != "vcard" {
		return
	}
	for _, f := range asList(card[1]) {
		field := asList(f)
		if len(field) != 4 || asString(field[2]) != "text" {
			continue
		}
		switch asString(field[0]) {
		case "fn", "org":
			ent.Name = ptr(clean(field[3]))
		case "email":
			ent.Email = ptr(clean(field[3]))
		case "tel":
			ent.Tel = ptr(clean(field[3]))
		case "adr":
			parts := asList(field[3])
			if len(parts) != 7 {
				continue
			}
			ent.Address = &vcardAdr{
				POBox: cleanAddr(parts[0]), ExtAddress: cleanAddr(parts[1]), StreetAddress: cleanAddr(parts[2]),
				Locality: cleanAddr(parts[3]), Region: cleanAddr(parts[4]), PostalCode: cleanAddr(parts[5]),
				Country: cleanAddr(parts[6]),
			}
		}
	}
}

// entityName is the name of the first entity with the role, else its handle.
func (d *rdapData) entityName(role string) *string {
	list := d.Entities[role]
	if len(list) == 0 {
		return nil
	}
	if n := list[0].Name; n != nil && *n != "" {
		return ptr(*n)
	}
	return strOrNil(list[0].Handle)
}

func clean(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strings.TrimSpace(fmt.Sprint(x))
	case bool:
		if x {
			return "True"
		}
		return "False"
	}
	b, _ := json.Marshal(v)
	return strings.TrimSpace(string(b))
}

func cleanAddr(v any) string {
	if l, ok := v.([]any); ok {
		parts := make([]string, 0, len(l))
		for _, p := range l {
			parts = append(parts, fmt.Sprint(p))
		}
		return strings.TrimSpace(strings.Join(parts, " "))
	}
	return clean(v)
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
