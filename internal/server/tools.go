package server

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/danielgtmn/domain-mcp/check"
)

// instructions are sent to clients when they connect.
const instructions = "Check whether domain names are available to register or already taken. " +
	"Uses RDAP (Registration Data Access Protocol) with WHOIS fallback. " +
	"Treat 'available' as a strong signal, not a purchase guarantee — " +
	"always confirm at a registrar before buying. Premium and reserved " +
	"names may still not be registerable."

// MaxBulk is the most names check_domains looks up per call; more are cut
// off and the answer says truncated.
const MaxBulk = 50

// TLDListURL is the documentation page with every supported TLD.
const TLDListURL = "https://github.com/danielgtmn/domain-mcp/wiki/Supported-TLDs"

// NewMCPServer returns the MCP server with the five tools.
func NewMCPServer(c *check.Checker, version, publicHost string) *sdk.Server {
	s := sdk.NewServer(&sdk.Implementation{
		Name:       "domain-mcp",
		Version:    version,
		WebsiteURL: "https://" + publicHost,
	}, &sdk.ServerOptions{Instructions: instructions})
	t := tools{c: c}
	t.register(s)
	return s
}

type tools struct{ c *check.Checker }

// objectOut is the output schema of every tool: a JSON object, as before.
var objectOut = &jsonschema.Schema{Type: "object", AdditionalProperties: &jsonschema.Schema{}}

type checkDomainIn struct {
	Domain     string `json:"domain" jsonschema:"Domain name to check (e.g. example.com, bücher.de)"`
	IncludeRaw bool   `json:"include_raw,omitempty" jsonschema:"Include the registry's raw answer (verbose). Default false"`
	UseCache   bool   `json:"use_cache,omitempty" jsonschema:"Reuse an answer from the last 5 minutes. Default true"`
}

type checkDomainsIn struct {
	Domains    []string `json:"domains" jsonschema:"Domain names to check (at most 50 per call)"`
	IncludeRaw bool     `json:"include_raw,omitempty" jsonschema:"Include the registries' raw answers (large). Default false"`
	UseCache   bool     `json:"use_cache,omitempty" jsonschema:"Reuse answers from the last 5 minutes. Default true"`
}

type domainInfoIn struct {
	Domain     string `json:"domain" jsonschema:"Domain name to look up"`
	IncludeRaw bool   `json:"include_raw,omitempty" jsonschema:"Include the registry's raw answer. Default false"`
}

type bulkOut struct {
	Count      int            `json:"count"`
	Truncated  *bool          `json:"truncated,omitempty"`
	Available  int            `json:"available"`
	Registered int            `json:"registered"`
	Other      int            `json:"other"`
	Results    []check.Result `json:"results"`
}

// infoOut is a result with the note domain_info adds for free names.
type infoOut struct {
	check.Result
	Note string `json:"-"`
}

func (o infoOut) MarshalJSON() ([]byte, error) {
	b, err := json.Marshal(o.Result)
	if err != nil || o.Note == "" {
		return b, err
	}
	note, _ := json.Marshal(o.Note)
	b = bytes.TrimSuffix(bytes.TrimSpace(b), []byte("}"))
	return append(append(append(b, `,"note":`...), note...), '}'), nil
}

type tldsOut struct {
	Count         int      `json:"count"`
	Source        string   `json:"source"`
	WhoisFallback bool     `json:"whois_fallback"`
	Wiki          string   `json:"wiki"`
	TLDs          []string `json:"tlds"`
}

type statusOut struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

func readOnly(title string, idempotent bool) *sdk.ToolAnnotations {
	return &sdk.ToolAnnotations{Title: title, ReadOnlyHint: true, IdempotentHint: idempotent, OpenWorldHint: ptr(true)}
}

func ptr[T any](v T) *T { return &v }

func (t tools) register(s *sdk.Server) {
	add(s, &sdk.Tool{
		Name: "check_domain",
		Description: "Check if a single domain is available or registered. " +
			"Returns the status (available, registered, unknown, invalid, unsupported or error), " +
			"registrar, dates and nameservers.",
		Annotations: readOnly("Check a domain", true),
	}, func(ctx context.Context, in checkDomainIn) (check.Result, error) {
		return t.c.Check(ctx, in.Domain, check.Options{IncludeRaw: in.IncludeRaw, NoCache: !in.UseCache}), nil
	})

	add(s, &sdk.Tool{
		Name: "check_domains",
		Description: "Check multiple domains in parallel (rate-limit friendly bulk check). " +
			"At most 50 names per call; more are cut off and truncated is true. " +
			"Returns summary counts plus a results list in the same order as the input.",
		Annotations: readOnly("Check several domains", true),
	}, func(ctx context.Context, in checkDomainsIn) (bulkOut, error) {
		if len(in.Domains) == 0 {
			return bulkOut{Results: []check.Result{}}, nil
		}
		names := in.Domains
		truncated := len(names) > MaxBulk
		if truncated {
			names = names[:MaxBulk]
		}
		results := t.c.CheckMany(ctx, names, check.Options{IncludeRaw: in.IncludeRaw, NoCache: !in.UseCache})
		out := bulkOut{Count: len(results), Truncated: &truncated, Results: results}
		for _, r := range results {
			switch r.Status {
			case check.StatusAvailable:
				out.Available++
			case check.StatusRegistered:
				out.Registered++
			}
		}
		out.Other = out.Count - out.Available - out.Registered
		return out, nil
	})

	add(s, &sdk.Tool{
		Name: "domain_info",
		Description: "Get registration details for a domain (registrar, expiry, nameservers). " +
			"Same underlying check as check_domain; prefer this when you need WHOIS-like " +
			"metadata for a domain you already know is registered.",
		Annotations: readOnly("Domain registration details", true),
	}, func(ctx context.Context, in domainInfoIn) (infoOut, error) {
		r := t.c.Check(ctx, in.Domain, check.Options{IncludeRaw: in.IncludeRaw})
		out := infoOut{Result: r}
		if r.IsAvailable() {
			out.Note = "Domain appears unregistered — no registration record found."
		}
		return out, nil
	})

	add(s, &sdk.Tool{
		Name: "list_supported_tlds",
		Description: "List TLDs with a known RDAP service (IANA list plus built-in additions). " +
			"TLDs missing from this list may still work via the WHOIS fallback.",
		Annotations: readOnly("List supported TLDs", true),
	}, func(ctx context.Context, _ struct{}) (tldsOut, error) {
		tlds := t.c.SupportedTLDs(ctx)
		return tldsOut{
			Count:         len(tlds),
			Source:        "IANA RDAP bootstrap (dns.json) + built-in overrides",
			WhoisFallback: true,
			Wiki:          TLDListURL,
			TLDs:          tlds,
		}, nil
	})

	add(s, &sdk.Tool{
		Name:        "clear_domain_cache",
		Description: "Clear the in-memory domain check cache, so the next checks ask the registries again.",
		Annotations: &sdk.ToolAnnotations{Title: "Clear the cache", IdempotentHint: true, OpenWorldHint: ptr(false)},
	}, func(context.Context, struct{}) (statusOut, error) {
		t.c.ClearCache()
		return statusOut{Status: "ok", Message: "Domain check cache cleared"}, nil
	})
}

// add registers a tool whose answer is a JSON object: the structured
// content, and the same object as indented JSON text for clients that
// only read text (as before).
func add[In, Out any](s *sdk.Server, tool *sdk.Tool, fn func(context.Context, In) (Out, error)) {
	tool.OutputSchema = objectOut
	tool.InputSchema = inputSchema[In]()
	sdk.AddTool(s, tool, func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, Out, error) {
		out, err := fn(ctx, in)
		if err != nil {
			var zero Out
			return nil, zero, err
		}
		text, err := marshalIndent(out)
		if err != nil {
			var zero Out
			return nil, zero, err
		}
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: text}}}, out, nil
	})
}

// defaults are the argument defaults; the SDK fills them in before the
// handler runs.
var defaults = map[string]string{"include_raw": "false", "use_cache": "true"}

func inputSchema[In any]() *jsonschema.Schema {
	sch, err := jsonschema.For[In](nil)
	if err != nil {
		panic("server: input schema: " + err.Error())
	}
	sch.Type = "object"
	for name, p := range sch.Properties {
		// A missing list is refused, null is not a list.
		if len(p.Types) > 0 {
			for _, t := range p.Types {
				if t != "null" {
					p.Type, p.Types = t, nil
					break
				}
			}
		}
		if d, ok := defaults[name]; ok {
			p.Default = json.RawMessage(d)
		}
	}
	return sch
}

func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func marshalIndent(v any) (string, error) {
	b, err := marshalNoEscape(v)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, b, "", "  "); err != nil {
		return "", err
	}
	return buf.String(), nil
}
