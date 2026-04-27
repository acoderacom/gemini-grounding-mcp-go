package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/acoderacom/gemini-grounding-mcp-go/internal/grounding"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/genai"
)

// SearchInput is the typed argument for gemini_web_search.
type SearchInput struct {
	Query string `json:"query" jsonschema:"Search query."`
}

func registerSearch(srv *mcp.Server, gen Generator, cfg Config) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:  "gemini_web_search",
		Title: "Gemini Web Search",
		Description: "Search the web via Google Search grounding (Gemini API). " +
			"Returns a synthesized answer with inline citation markers ([1][2]…) " +
			"and a Sources list of titles+URLs.",
	}, searchHandler(gen, cfg))
}

func searchHandler(gen Generator, cfg Config) mcp.ToolHandlerFor[SearchInput, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in SearchInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.Query) == "" {
			return errorResult("Error: query is required."), nil, nil
		}

		ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()

		resp, err := gen.GenerateContent(ctx, cfg.Model, genai.Text(in.Query),
			&genai.GenerateContentConfig{
				Tools: []*genai.Tool{{GoogleSearch: &genai.GoogleSearch{}}},
			})
		if err != nil {
			return errorResult(formatGenErr("web search", err, cfg.Timeout)), nil, nil
		}

		raw := responseText(resp)
		if strings.TrimSpace(raw) == "" {
			return textResult(fmt.Sprintf("No search results for: %q", in.Query)), nil, nil
		}

		meta := candidateGrounding(resp)
		res := grounding.ApplyCitations(raw, meta)
		return textResult(fmt.Sprintf("Web search results for %q:\n\n%s%s",
			in.Query, res.Text, res.SourcesBlock)), nil, nil
	}
}

// responseText concatenates Part.Text from the first candidate. Defensive
// against nil candidates / nil Content (resp.Text() panics in those cases).
func responseText(resp *genai.GenerateContentResponse) string {
	if resp == nil || len(resp.Candidates) == 0 || resp.Candidates[0] == nil ||
		resp.Candidates[0].Content == nil {
		return ""
	}
	var sb strings.Builder
	for _, p := range resp.Candidates[0].Content.Parts {
		if p != nil {
			sb.WriteString(p.Text)
		}
	}
	return sb.String()
}

// candidateGrounding returns the first candidate's grounding metadata, if any.
func candidateGrounding(resp *genai.GenerateContentResponse) *genai.GroundingMetadata {
	if resp == nil || len(resp.Candidates) == 0 {
		return nil
	}
	return resp.Candidates[0].GroundingMetadata
}
