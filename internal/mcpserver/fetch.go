package mcpserver

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/acoderacom/gemini-grounding-mcp-go/internal/grounding"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/genai"
)

const maxFetchURLs = 20

// FetchInput is the typed argument for gemini_web_fetch.
type FetchInput struct {
	URLs   []string `json:"urls" jsonschema:"List of http(s) URLs to fetch (max 20)."`
	Prompt string   `json:"prompt,omitempty" jsonschema:"Instruction for the model. Defaults to a concise summary."`
}

const defaultFetchInstruction = "Read the page(s) and produce a concise, factual summary. " +
	"Preserve key data points, headings, and quotes verbatim where useful."

func registerFetch(srv *mcp.Server, gen Generator, cfg Config) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:  "gemini_web_fetch",
		Title: "Gemini Web Fetch",
		Description: "Fetch and process URL content via Gemini's url_context tool. " +
			"Provide one or more http(s) URLs and an optional instruction. " +
			"Returns Gemini's processed answer with citations and source list. Up to 20 URLs per call.",
	}, fetchHandler(gen, cfg))
}

func fetchHandler(gen Generator, cfg Config) mcp.ToolHandlerFor[FetchInput, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in FetchInput) (*mcp.CallToolResult, any, error) {
		if len(in.URLs) == 0 {
			return errorResult("Error: at least one URL is required."), nil, nil
		}
		if len(in.URLs) > maxFetchURLs {
			return errorResult(fmt.Sprintf("Error: too many URLs (%d > %d).",
				len(in.URLs), maxFetchURLs)), nil, nil
		}

		validated, errs := validateURLs(in.URLs)
		validated = dedupURLs(validated)
		if len(validated) == 0 {
			return errorResult(fmt.Sprintf("Error: no valid URL provided. %s",
				strings.Join(errs, "; "))), nil, nil
		}

		instruction := strings.TrimSpace(in.Prompt)
		if instruction == "" {
			instruction = defaultFetchInstruction
		}
		userMessage := fmt.Sprintf("%s\n\nURLs:\n%s", instruction, strings.Join(validated, "\n"))

		ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()

		resp, err := gen.GenerateContent(ctx, cfg.Model, genai.Text(userMessage),
			&genai.GenerateContentConfig{
				Tools: []*genai.Tool{
					{URLContext: &genai.URLContext{}},
					{GoogleSearch: &genai.GoogleSearch{}},
				},
			})
		if err != nil {
			return errorResult(formatGenErr("web fetch", err, cfg.Timeout)), nil, nil
		}

		raw := responseText(resp)
		if strings.TrimSpace(raw) == "" {
			return textResult(fmt.Sprintf("No content returned for URLs: %s",
				strings.Join(validated, ", "))), nil, nil
		}

		meta := candidateGrounding(resp)
		res := grounding.ApplyCitations(raw, meta)

		var warning string
		if len(errs) > 0 {
			warning = fmt.Sprintf("[Warning] Skipped invalid URLs:\n%s\n\n", strings.Join(errs, "\n"))
		}
		return textResult(fmt.Sprintf("%s%s%s", warning, res.Text, res.SourcesBlock)), nil, nil
	}
}

// dedupURLs preserves order and drops repeats.
func dedupURLs(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, u := range in {
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

// validateURLs returns the http(s) URLs that parse cleanly, plus a list of
// human-readable errors for the rest.
func validateURLs(in []string) (valid []string, errs []string) {
	valid = make([]string, 0, len(in))
	for _, raw := range in {
		u, err := url.Parse(raw)
		if err != nil {
			errs = append(errs, fmt.Sprintf("Malformed URL: %s", raw))
			continue
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			errs = append(errs, fmt.Sprintf("Unsupported protocol: %s", raw))
			continue
		}
		if u.Host == "" {
			errs = append(errs, fmt.Sprintf("Malformed URL: %s", raw))
			continue
		}
		valid = append(valid, u.String())
	}
	return valid, errs
}
