// Command gentlds writes wiki/Supported-TLDs.md: every TLD with a known
// RDAP service (the IANA list plus check.Overrides).
//
//	go run ./internal/gentlds        (or: make tlds)
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/danielgtmn/domain-mcp/check"
)

const out = "wiki/Supported-TLDs.md"

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	iana, desc, ver, err := check.New(check.Config{}).Endpoints(ctx)
	if err != nil {
		log.Fatal(err)
	}
	text := render(iana, check.Overrides, desc, ver, time.Now().UTC())
	if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Wrote %s (%d bytes); IANA %d, overrides %d\n", out, len(text), len(iana), len(check.Overrides))
}

type row struct{ tld, url, source string }

func render(iana, overrides map[string]string, desc, ver string, now time.Time) string {
	set := map[string]bool{}
	for t := range iana {
		set[t] = true
	}
	for t := range overrides {
		set[t] = true
	}
	var rows []row
	for t := range set {
		iu, inIANA := iana[t]
		ou, inOver := overrides[t]
		switch {
		case inIANA && inOver && iu != ou:
			rows = append(rows, row{t, ou, "override*"})
		case inOver && !inIANA:
			rows = append(rows, row{t, ou, "override"})
		default:
			rows = append(rows, row{t, iu, "IANA"})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].tld < rows[j].tld })

	var only, star int
	counts := map[string]int{}
	for _, r := range rows {
		switch r.source {
		case "override":
			only++
		case "override*":
			star++
		}
		counts[prefix(r.tld)]++
	}
	if desc == "" {
		desc = "IANA RDAP DNS bootstrap"
	}
	if ver == "" {
		ver = "n/a"
	}

	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	p("# Supported TLDs")
	p("")
	p("Every TLD with a known **RDAP** service that domain-mcp asks first.")
	p("")
	p("> **Generated:** %s  ", now.Format("2006-01-02 15:04 UTC"))
	p("> **IANA source:** [%[1]s](%[1]s)  ", check.IANABootstrapURL)
	p("> **Bootstrap meta:** %s (`%s`)  ", desc, ver)
	p("> **Total rows:** **%d**  ", len(rows))
	p("> **of which override-only:** %d  · **override replaces IANA URL:** %d", only, star)
	p("")
	p("Regenerate this page:")
	p("")
	p("```bash")
	p("make tlds")
	p("```")
	p("")
	p("## How support works")
	p("")
	p("| Layer | Coverage | Notes |")
	p("|-------|----------|--------|")
	p("| **RDAP (this table)** | All rows below | Preferred path — structured answers |")
	p("| **Built-in additions** | Marked `override` / `override*` | Services IANA does not list (e.g. `.de`) |")
	p("| **WHOIS fallback** | Most other TLDs | Via IANA `whois:` referral — **not listed** (thousands of names, text formats vary) |")
	p("")
	p("- `override` = TLD only known through the built-in additions (not in the IANA list).")
	p("- `override*` = IANA lists a service; the built-in one **replaces** it.")
	p("- A TLD **missing** here may still work via WHOIS (`method: whois` in results).")
	p("")
	p("## Availability disclaimer")
	p("")
	p("“Available” means no registration record was found. It is **not** a purchase guarantee. Premium, reserved, or policy-blocked names may still be unregistrable.")
	p("")
	p("## Index by prefix")
	p("")
	p("| Prefix | Count |")
	p("|--------|------:|")
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if (keys[i] == "xn--") != (keys[j] == "xn--") {
			return keys[i] == "xn--"
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		p("| `%s` | %d |", k, counts[k])
	}
	p("")
	p("## Full RDAP TLD table")
	p("")
	p("All **%d** labels, sorted alphabetically (ASCII / punycode as published).", len(rows))
	p("")
	p("| TLD | RDAP base URL | Source |")
	p("|-----|---------------|--------|")
	for _, r := range rows {
		p("| `.%s` | `%s` | %s |", r.tld, strings.ReplaceAll(r.url, "|", `\|`), r.source)
	}
	p("")
	p("## Related")
	p("")
	p("- Live tool: `list_supported_tlds`")
	p("- [Architecture](Architecture)")
	p("- [Tools](Tools)")
	p("- [FAQ](FAQ)")
	return b.String()
}

func prefix(tld string) string {
	if strings.HasPrefix(tld, "xn--") {
		return "xn--"
	}
	return tld[:1]
}
