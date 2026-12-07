package check

import (
	"encoding/json"
	"time"
)

// Status is the overall answer for a domain name.
type Status string

const (
	// StatusAvailable: no registration record was found. A strong signal,
	// not a guarantee: premium and reserved names may still be blocked.
	StatusAvailable Status = "available"
	// StatusRegistered: a registration record was found.
	StatusRegistered Status = "registered"
	// StatusUnknown: the registry answered, but the answer could not be
	// read as free or taken.
	StatusUnknown Status = "unknown"
	// StatusInvalid: the input is not a domain name that can be looked up.
	StatusInvalid Status = "invalid"
	// StatusUnsupported: the TLD has no registration data service and the
	// fallback was off or failed.
	StatusUnsupported Status = "unsupported"
	// StatusError: network failure, rate limit or a broken answer.
	StatusError Status = "error"
)

// Method says where an answer came from.
type Method string

const (
	MethodRDAP  Method = "rdap"
	MethodWHOIS Method = "whois"
	// MethodNone: nothing was asked (invalid input).
	MethodNone Method = "none"
)

// Result is the outcome of one check. Its JSON form is the public
// contract of the MCP tools and the /api/check endpoint: field names,
// order and null-versus-empty-string are kept exactly as they were.
type Result struct {
	Domain        string   `json:"domain"`
	Status        Status   `json:"status"`
	Method        Method   `json:"method"`
	Available     *bool    `json:"available"`
	TLD           *string  `json:"tld"`
	UnicodeDomain *string  `json:"unicode_domain"`
	Registrar     *string  `json:"registrar"`
	Registrant    *string  `json:"registrant"`
	Nameservers   []string `json:"nameservers"`
	StatusCodes   []string `json:"status_codes"`
	Created       *string  `json:"created"`
	Updated       *string  `json:"updated"`
	Expires       *string  `json:"expires"`
	RDAPURL       *string  `json:"rdap_url"`
	WhoisServer   *string  `json:"whois_server"`
	Message       *string  `json:"message"`
	Error         *string  `json:"error"`
	CheckedAt     *string  `json:"checked_at"`
	// Raw is the registry answer, only filled when asked for
	// (Options.IncludeRaw): the summarised registration data for RDAP,
	// {"whois_text": ...} for WHOIS, JSON null when there is none.
	Raw json.RawMessage `json:"raw,omitempty"`

	// raw is kept for the cache, so a later call with IncludeRaw gets it.
	raw json.RawMessage
}

// IsAvailable reports whether the name looked free.
func (r Result) IsAvailable() bool { return r.Available != nil && *r.Available }

func ptr[T any](v T) *T { return &v }

// strOrNil is a *string that is nil for "".
func strOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// nowISO is the check time as before: UTC with microseconds and +00:00.
func nowISO(now time.Time) *string {
	return ptr(isoTime(now.UTC(), true))
}

// isoTime formats like Python's datetime.isoformat: microseconds only when
// not zero, the offset as +hh:mm (no Z). Without a zone (hasZone false)
// no offset is written.
func isoTime(t time.Time, hasZone bool) string {
	s := t.Format("2006-01-02T15:04:05")
	if us := t.Nanosecond() / 1000; us != 0 {
		s += "." + pad6(us)
	}
	if hasZone {
		s += t.Format("-07:00")
	}
	return s
}

func pad6(n int) string {
	b := []byte("000000")
	for i := 5; i >= 0 && n > 0; i-- {
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b)
}

func (r Result) withoutRaw() Result {
	r.Raw = nil
	r.Nameservers = append([]string{}, r.Nameservers...)
	r.StatusCodes = append([]string{}, r.StatusCodes...)
	return r
}
