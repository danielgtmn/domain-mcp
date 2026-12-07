package check

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		in, ascii, unicode, tld string
	}{
		{"Example.COM", "example.com", "example.com", "com"},
		{"https://Example.com/path?q=1", "example.com", "example.com", "com"},
		{"  example.com.  ", "example.com", "example.com", "com"},
		{"user@example.com:8080", "example.com", "example.com", "com"},
		{"http://example.com#top", "example.com", "example.com", "com"},
		{"münchen.de", "xn--mnchen-3ya.de", "münchen.de", "de"},
		{"xn--mnchen-3ya.de", "xn--mnchen-3ya.de", "münchen.de", "de"},
		{"bücher.de", "xn--bcher-kva.de", "bücher.de", "de"},
		{"sub.example.co.uk", "sub.example.co.uk", "sub.example.co.uk", "uk"},
	}
	for _, tt := range tests {
		n, err := Normalize(tt.in)
		if err != nil {
			t.Errorf("Normalize(%q): %v", tt.in, err)
			continue
		}
		if n.ASCII != tt.ascii || n.Unicode != tt.unicode || n.TLD != tt.tld {
			t.Errorf("Normalize(%q) = %q, %q, %q; want %q, %q, %q", tt.in, n.ASCII, n.Unicode, n.TLD, tt.ascii, tt.unicode, tt.tld)
		}
	}
}

// The messages are part of the contract (Result.Message); they are the
// ones the earlier version gave.
func TestNormalizeRejects(t *testing.T) {
	tests := []struct{ in, msg string }{
		{"   ", "Domain is empty"},
		{"", "Domain is empty"},
		{"...", "Domain is empty after cleaning"},
		{"localhost", "Domain must include a name and TLD (e.g. example.com)"},
		{"not-a-domain", "Domain must include a name and TLD (e.g. example.com)"},
		{"foo..com", "Domain contains an empty label"},
		{"-bad.com", "Invalid domain label '-bad': Label must not start or end with a hyphen"},
		{"bad-.com", "Invalid domain label 'bad-': Label must not start or end with a hyphen"},
		{"ab--cd.com", "Invalid domain label 'ab--cd': Label has disallowed hyphens in 3rd and 4th position"},
		{"foo_bar.com", "Invalid domain label 'foo_bar': Codepoint U+005F at position 4 of 'foo_bar' not allowed"},
		{"xn--.com", "Invalid domain label 'xn--': Malformed A-label, no Punycode eligible content found"},
		{strings.Repeat("a", 64) + ".com", "Label too long: aaaaaaaaaaaaaaaaaaaa…"},
		{strings.Repeat("a.", 127) + "com", "Domain exceeds 253 characters"},
	}
	for _, tt := range tests {
		_, err := Normalize(tt.in)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("Normalize(%q) error = %v, want a ValidationError", tt.in, err)
			continue
		}
		if err.Error() != tt.msg {
			t.Errorf("Normalize(%q) error = %q, want %q", tt.in, err, tt.msg)
		}
	}
}

func TestNormalizeRejectsBadInternationalLabel(t *testing.T) {
	// A combining mark cannot start a label (IDNA 2008).
	if _, err := Normalize("́abc.com"); err == nil {
		t.Fatal("want an error for a label starting with a combining mark")
	}
}

func FuzzNormalize(f *testing.F) {
	for _, s := range []string{"example.com", "münchen.de", "https://a.b/c", "-x.com", "xn--zca.de", "a..b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := Normalize(s)
		if err != nil {
			return
		}
		if len(n.Labels) < 2 || n.TLD != n.Labels[len(n.Labels)-1] {
			t.Fatalf("Normalize(%q) = %+v", s, n)
		}
		for _, l := range n.Labels {
			if !labelRE.MatchString(l) {
				t.Fatalf("Normalize(%q): label %q", s, l)
			}
		}
	})
}
