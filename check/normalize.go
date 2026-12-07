package check

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

// Name is a domain name ready for lookup.
type Name struct {
	// ASCII is the lowercase A-label form ("xn--mnchen-3ya.de").
	ASCII string
	// Unicode is the U-label form ("münchen.de"); equal to ASCII for
	// names without international labels.
	Unicode string
	// TLD is the last label in ASCII form ("de").
	TLD string
	// Labels are the ASCII labels in order.
	Labels []string
}

// ValidationError says why a string is not a domain name that can be
// looked up. Its text is meant for people and lands in Result.Message.
type ValidationError struct{ msg string }

func (e *ValidationError) Error() string { return e.msg }

func invalid(format string, a ...any) error {
	return &ValidationError{msg: fmt.Sprintf(format, a...)}
}

// labelRE is what a label must look like once in ASCII form: letters,
// digits and hyphens, not at the start or end, or an xn-- label.
var labelRE = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?|xn--[a-z0-9-]{1,59})$`)

// idnaProfile validates international labels by the IDNA 2008 rules for
// registration (no mapping: input is lowercased before).
var idnaProfile = idna.New(
	idna.ValidateForRegistration(),
	idna.Transitional(false),
)

// Normalize turns user input into a domain name for lookup. It accepts a
// pasted URL (scheme, user info, port, path, query and fragment are
// dropped), surrounding dots and any case, and converts international
// labels to their ASCII form. It returns a *ValidationError for empty,
// malformed or overlong names and for names without a TLD.
func Normalize(domain string) (Name, error) {
	raw := strings.ToLower(strings.TrimSpace(domain))
	if raw == "" {
		return Name{}, invalid("Domain is empty")
	}

	if _, after, ok := strings.Cut(raw, "://"); ok {
		raw = after
	}
	raw, _, _ = strings.Cut(raw, "/")
	raw, _, _ = strings.Cut(raw, "?")
	raw, _, _ = strings.Cut(raw, "#")
	if i := strings.LastIndex(raw, "@"); i >= 0 {
		raw = raw[i+1:]
	}
	if strings.Contains(raw, ":") && !strings.HasPrefix(raw, "[") {
		i := strings.LastIndex(raw, ":")
		if isDigits(raw[i+1:]) {
			raw = raw[:i]
		}
	}

	raw = strings.ToLower(strings.Trim(raw, "."))
	if raw == "" {
		return Name{}, invalid("Domain is empty after cleaning")
	}
	if utf8.RuneCountInString(raw) > 253 {
		return Name{}, invalid("Domain exceeds 253 characters")
	}

	labels := strings.Split(raw, ".")
	if len(labels) < 2 {
		return Name{}, invalid("Domain must include a name and TLD (e.g. example.com)")
	}

	asciiLabels := make([]string, 0, len(labels))
	unicodeLabels := make([]string, 0, len(labels))
	for _, label := range labels {
		if label == "" {
			return Name{}, invalid("Domain contains an empty label")
		}
		if utf8.RuneCountInString(label) > 63 {
			return Name{}, invalid("Label too long: %s…", firstRunes(label, 20))
		}
		ace, err := toASCIILabel(label)
		if err != nil {
			return Name{}, invalid("Invalid domain label '%s': %s", label, err)
		}
		if !labelRE.MatchString(ace) {
			return Name{}, invalid("Invalid domain label: %s", label)
		}
		asciiLabels = append(asciiLabels, ace)
		if u, err := toUnicodeLabel(ace); err == nil {
			unicodeLabels = append(unicodeLabels, u)
		} else {
			unicodeLabels = append(unicodeLabels, ace)
		}
	}

	return Name{
		ASCII:   strings.Join(asciiLabels, "."),
		Unicode: strings.Join(unicodeLabels, "."),
		TLD:     asciiLabels[len(asciiLabels)-1],
		Labels:  asciiLabels,
	}, nil
}

// toASCIILabel converts one label to its A-label form and checks it.
// ASCII labels get the hyphen and character checks of IDNA 2008 with the
// same wording people saw before; international labels go through the
// IDNA registration profile.
func toASCIILabel(label string) (string, error) {
	if isASCII(label) {
		if strings.HasPrefix(label, "xn--") {
			if _, err := toUnicodeLabel(label); err != nil {
				return "", err
			}
			return label, nil
		}
		if err := checkASCIILabel(label); err != nil {
			return "", err
		}
		return label, nil
	}
	if strings.ContainsFunc(label, isUnicodeDot) {
		return "", errors.New("label contains a full stop")
	}
	ace, err := idnaProfile.ToASCII(label)
	if err != nil {
		return "", idnaError(err)
	}
	if len(ace) > 63 {
		return "", errors.New("Label too long")
	}
	return ace, nil
}

// toUnicodeLabel decodes and validates an A-label.
func toUnicodeLabel(ace string) (string, error) {
	if !strings.HasPrefix(ace, "xn--") {
		return ace, nil
	}
	rest := ace[len("xn--"):]
	if rest == "" {
		return "", errors.New("Malformed A-label, no Punycode eligible content found")
	}
	if strings.HasSuffix(rest, "-") {
		return "", errors.New("A-label must not end with a hyphen")
	}
	u, err := idnaProfile.ToUnicode(ace)
	if err != nil {
		return "", errors.New("Invalid A-label")
	}
	return u, nil
}

// checkASCIILabel applies the IDNA 2008 rules to an all-ASCII label.
func checkASCIILabel(label string) error {
	if len(label) >= 4 && label[2:4] == "--" {
		return errors.New("Label has disallowed hyphens in 3rd and 4th position")
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return errors.New("Label must not start or end with a hyphen")
	}
	for i := 0; i < len(label); i++ {
		c := label[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			continue
		}
		return fmt.Errorf("Codepoint U+%04X at position %d of '%s' not allowed", c, i+1, label)
	}
	return nil
}

// idnaError keeps the library's message readable without its prefix.
func idnaError(err error) error {
	msg := strings.TrimPrefix(err.Error(), "idna: ")
	return errors.New(msg)
}

func isUnicodeDot(r rune) bool {
	return r == '。' || r == '．' || r == '｡'
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func firstRunes(s string, n int) string {
	i := 0
	for j := range s {
		if i == n {
			return s[:j]
		}
		i++
	}
	return s
}
