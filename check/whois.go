package check

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"time"
)

// IANAWhois is where the WHOIS server of a TLD is looked up.
const IANAWhois = "whois.iana.org"

// whoisTimeout bounds connecting and each read; a read that times out
// ends the answer (some servers keep the connection open).
const whoisTimeout = 8 * time.Second

// Patterns that usually mean "not registered" (registry-specific).
var whoisAvailable = compileAll(`(?i)`,
	`no match`,
	`not found`,
	`no entries found`,
	`no data found`,
	`status:\s*free`,
	`status:\s*available`,
	`domain not found`,
	`nothing found`,
	`no object found`,
	`is free`,
	`is available for registration`,
	`available for purchase`,
	`no whois information`,
	`%\s*no match`,
	`not registered`,
	`no records matching`,
	`the queried object does not exist`,
	`domain name not known`,
)

// Patterns that usually mean "registered".
var whoisRegistered = compileAll(`(?i)`,
	`domain name:\s*\S+`,
	`nserver:`,
	`name server:`,
	`registrar:`,
	`creation date:`,
	`created:`,
	`registry expiry date:`,
	`paid-till:`,
	`status:\s*(?:active|ok|client)`,
)

var (
	whoisServerRE = regexp.MustCompile(`(?im)^\s*whois:\s*(\S+)`)
	referralRE    = regexp.MustCompile(`(?im)^\s*(?:whois server|registrar whois server):\s*(\S+)`)
	registrarRE   = regexp.MustCompile(`(?im)^\s*registrar:\s*(.+)$`)
	nameserverRE  = regexp.MustCompile(`(?im)^\s*(?:nserver|name server|nameserver)\s*:?\s*(\S+)`)
	createdRE     = regexp.MustCompile(`(?im)^\s*(?:creation date|created|registered on|created on)\s*:\s*(.+)$`)
	expiresRE     = regexp.MustCompile(`(?im)^\s*(?:registry expiry date|expiry date|expiration date|expires|paid-till)\s*:\s*(.+)$`)
	updatedRE     = regexp.MustCompile(`(?im)^\s*(?:updated date|last updated|last-update|modified)\s*:\s*(.+)$`)
)

func compileAll(flags string, patterns ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		out[i] = regexp.MustCompile(flags + p)
	}
	return out
}

// whoisAnswer is what the WHOIS fallback found.
type whoisAnswer struct {
	available   *bool
	text        string
	server      string
	registrar   string
	nameservers []string
	created     string
	expires     string
	updated     string
	message     string
}

// whoisDialer opens the TCP connection to a WHOIS server; tests replace it.
type whoisDialer func(ctx context.Context, server string) (net.Conn, error)

func dialWhois(ctx context.Context, server string) (net.Conn, error) {
	d := net.Dialer{Timeout: whoisTimeout}
	return d.DialContext(ctx, "tcp", net.JoinHostPort(server, "43"))
}

// whoisQuery sends one query and reads the answer until the server closes
// the connection, a read times out, or maxBody is reached.
func whoisQuery(ctx context.Context, dial whoisDialer, server, query string) (string, error) {
	conn, err := dial(ctx, server)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetWriteDeadline(dl)
	} else {
		_ = conn.SetWriteDeadline(time.Now().Add(whoisTimeout))
	}
	if _, err := io.WriteString(conn, strings.TrimSpace(query)+"\r\n"); err != nil {
		return "", err
	}
	var buf []byte
	chunk := make([]byte, 4096)
	for len(buf) < maxBody {
		_ = conn.SetReadDeadline(time.Now().Add(whoisTimeout))
		n, err := conn.Read(chunk)
		buf = append(buf, chunk[:n]...)
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, io.EOF) {
				break
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				break
			}
			return "", err
		}
	}
	return strings.ToValidUTF8(string(buf), "�"), nil
}

func firstMatch(re *regexp.Regexp, text string) string {
	m := re.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func allMatches(re *regexp.Regexp, text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		v := strings.ToLower(strings.TrimRight(strings.TrimSpace(m[1]), "."))
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// classify reads a WHOIS answer as free (true), taken (false) or unknown (nil).
func classify(text string) *bool {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	for _, re := range whoisAvailable {
		if re.MatchString(text) {
			return ptr(true)
		}
	}
	for _, re := range whoisRegistered {
		if re.MatchString(text) {
			return ptr(false)
		}
	}
	return nil
}

// lookupWhois asks IANA for the TLD's WHOIS server, then that server for
// the domain, following one referral (thin registries).
func lookupWhois(ctx context.Context, dial whoisDialer, domain, tld string) whoisAnswer {
	ianaText, err := whoisQuery(ctx, dial, IANAWhois, tld)
	if err != nil {
		return whoisAnswer{message: fmt.Sprintf("Failed to query IANA WHOIS: %v", err)}
	}
	server := firstMatch(whoisServerRE, ianaText)
	if server == "" {
		return whoisAnswer{text: ianaText, message: fmt.Sprintf("No WHOIS server listed by IANA for TLD .%s", tld)}
	}
	text, err := whoisQuery(ctx, dial, server, domain)
	if err != nil {
		return whoisAnswer{server: server, message: fmt.Sprintf("WHOIS query to %s failed: %v", server, err)}
	}
	if ref := firstMatch(referralRE, text); ref != "" && !strings.EqualFold(ref, server) {
		if referred, err := whoisQuery(ctx, dial, ref, domain); err == nil && strings.TrimSpace(referred) != "" {
			text, server = referred, ref
		}
	}
	a := whoisAnswer{
		available:   classify(text),
		text:        text,
		server:      server,
		registrar:   firstMatch(registrarRE, text),
		nameservers: allMatches(nameserverRE, text),
		created:     firstMatch(createdRE, text),
		expires:     firstMatch(expiresRE, text),
		updated:     firstMatch(updatedRE, text),
	}
	if a.available == nil {
		a.message = "WHOIS response could not be classified as free or taken"
	}
	return a
}
