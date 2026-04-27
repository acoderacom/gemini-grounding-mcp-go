package mcpserver

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/genai"
)

// fakeGen is a Generator stub for handler tests.
type fakeGen struct {
	resp     *genai.GenerateContentResponse
	err      error
	gotModel string
	gotCfg   *genai.GenerateContentConfig
	gotMsg   string
}

func (f *fakeGen) GenerateContent(
	_ context.Context,
	model string,
	contents []*genai.Content,
	cfg *genai.GenerateContentConfig,
) (*genai.GenerateContentResponse, error) {
	f.gotModel = model
	f.gotCfg = cfg
	if len(contents) > 0 && len(contents[0].Parts) > 0 {
		f.gotMsg = contents[0].Parts[0].Text
	}
	return f.resp, f.err
}

func newRespWithText(text string) *genai.GenerateContentResponse {
	return &genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{{
			Content: &genai.Content{Parts: []*genai.Part{{Text: text}}},
		}},
	}
}

func TestSearchHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     SearchInput
		fake      *fakeGen
		wantText  string
		wantError bool
	}{
		{
			name:      "empty query errors",
			input:     SearchInput{Query: "  "},
			fake:      &fakeGen{},
			wantText:  "Error: query is required.",
			wantError: true,
		},
		{
			name:      "generator error surfaces as tool error",
			input:     SearchInput{Query: "kittens"},
			fake:      &fakeGen{err: errors.New("boom")},
			wantText:  "Error during web search: boom",
			wantError: true,
		},
		{
			name:     "empty response yields no-results message",
			input:    SearchInput{Query: "kittens"},
			fake:     &fakeGen{resp: newRespWithText("")},
			wantText: `No search results for: "kittens"`,
		},
		{
			name:     "successful response includes header",
			input:    SearchInput{Query: "kittens"},
			fake:     &fakeGen{resp: newRespWithText("answer body")},
			wantText: "Web search results for \"kittens\":\n\nanswer body",
		},
	}

	cfg := Config{Model: "test-model", Timeout: time.Second}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := searchHandler(tt.fake, cfg)
			res, _, err := h(context.Background(), nil, tt.input)
			if err != nil {
				t.Fatalf("handler returned error: %v", err)
			}
			if res.IsError != tt.wantError {
				t.Errorf("IsError = %v, want %v", res.IsError, tt.wantError)
			}
			gotText := textFromResult(t, res)
			if !strings.Contains(gotText, tt.wantText) {
				t.Errorf("text = %q, want contains %q", gotText, tt.wantText)
			}
		})
	}
}

func TestFetchHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     FetchInput
		fake      *fakeGen
		wantText  string
		wantError bool
	}{
		{
			name:      "no urls errors",
			input:     FetchInput{},
			fake:      &fakeGen{},
			wantText:  "at least one URL is required",
			wantError: true,
		},
		{
			name:      "too many urls errors",
			input:     FetchInput{URLs: tooManyURLs()},
			fake:      &fakeGen{},
			wantText:  "too many URLs",
			wantError: true,
		},
		{
			name:      "all invalid urls errors",
			input:     FetchInput{URLs: []string{"ftp://x", "not a url"}},
			fake:      &fakeGen{},
			wantText:  "no valid URL provided",
			wantError: true,
		},
		{
			name:     "valid url with empty response",
			input:    FetchInput{URLs: []string{"https://example.com"}},
			fake:     &fakeGen{resp: newRespWithText("")},
			wantText: "No content returned for URLs: https://example.com",
		},
		{
			name:     "mixed urls warns and proceeds",
			input:    FetchInput{URLs: []string{"https://example.com", "ftp://nope"}},
			fake:     &fakeGen{resp: newRespWithText("done")},
			wantText: "[Warning] Skipped invalid URLs:",
		},
	}

	cfg := Config{Model: "test-model", Timeout: time.Second}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := fetchHandler(tt.fake, cfg)
			res, _, err := h(context.Background(), nil, tt.input)
			if err != nil {
				t.Fatalf("handler returned error: %v", err)
			}
			if res.IsError != tt.wantError {
				t.Errorf("IsError = %v, want %v", res.IsError, tt.wantError)
			}
			gotText := textFromResult(t, res)
			if !strings.Contains(gotText, tt.wantText) {
				t.Errorf("text = %q, want contains %q", gotText, tt.wantText)
			}
		})
	}
}

func TestValidateURLs(t *testing.T) {
	t.Parallel()
	valid, errs := validateURLs([]string{
		"https://example.com",
		"http://x.test/path",
		"ftp://nope",
		"not a url",
		"https://",
	})
	if len(valid) != 2 {
		t.Errorf("valid count = %d, want 2 (got %v)", len(valid), valid)
	}
	if len(errs) != 3 {
		t.Errorf("errs count = %d, want 3 (got %v)", len(errs), errs)
	}
}

func TestDedupURLs(t *testing.T) {
	t.Parallel()
	got := dedupURLs([]string{"https://a", "https://b", "https://a", "https://c", "https://b"})
	want := []string{"https://a", "https://b", "https://c"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d (got %v)", len(got), len(want), got)
	}
	for i, v := range want {
		if got[i] != v {
			t.Errorf("got[%d] = %q, want %q", i, got[i], v)
		}
	}
}

func TestFormatGenErrTimeout(t *testing.T) {
	t.Parallel()
	got := formatGenErr("web search", context.DeadlineExceeded, 5*time.Second)
	if !strings.Contains(got, "timed out after 5s") {
		t.Errorf("got %q, want contains 'timed out after 5s'", got)
	}
	got = formatGenErr("web search", errors.New("boom"), 5*time.Second)
	if !strings.Contains(got, "boom") {
		t.Errorf("got %q, want contains 'boom'", got)
	}
}

func TestResponseText(t *testing.T) {
	t.Parallel()
	if got := responseText(nil); got != "" {
		t.Errorf("nil resp = %q, want empty", got)
	}
	empty := &genai.GenerateContentResponse{}
	if got := responseText(empty); got != "" {
		t.Errorf("empty resp = %q, want empty", got)
	}
	noContent := &genai.GenerateContentResponse{Candidates: []*genai.Candidate{{}}}
	if got := responseText(noContent); got != "" {
		t.Errorf("nil content = %q, want empty", got)
	}
	withParts := &genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{{
			Content: &genai.Content{Parts: []*genai.Part{nil, {Text: "hello"}, {Text: " world"}}},
		}},
	}
	if got := responseText(withParts); got != "hello world" {
		t.Errorf("parts merge = %q, want %q", got, "hello world")
	}
}

func TestCandidateGrounding(t *testing.T) {
	t.Parallel()
	if got := candidateGrounding(nil); got != nil {
		t.Errorf("nil resp = %v, want nil", got)
	}
	empty := &genai.GenerateContentResponse{}
	if got := candidateGrounding(empty); got != nil {
		t.Errorf("no candidates = %v, want nil", got)
	}
	meta := &genai.GroundingMetadata{}
	with := &genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{{GroundingMetadata: meta}},
	}
	if got := candidateGrounding(with); got != meta {
		t.Errorf("got %v, want %v", got, meta)
	}
}

func TestNewRegistersTools(t *testing.T) {
	t.Parallel()
	srv := New(&fakeGen{}, &mcp.Implementation{Name: "t", Version: "0"})
	if srv == nil {
		t.Fatal("New returned nil")
	}
}

func TestNewAppliesOptions(t *testing.T) {
	t.Parallel()
	cfg := Config{Model: DefaultModel, Timeout: DefaultTimeout}
	WithModel("custom")(&cfg)
	WithTimeout(2 * time.Second)(&cfg)
	if cfg.Model != "custom" {
		t.Errorf("Model = %q, want custom", cfg.Model)
	}
	if cfg.Timeout != 2*time.Second {
		t.Errorf("Timeout = %v, want 2s", cfg.Timeout)
	}

	// Empty/zero overrides are ignored.
	WithModel("")(&cfg)
	WithTimeout(0)(&cfg)
	if cfg.Model != "custom" || cfg.Timeout != 2*time.Second {
		t.Errorf("zero overrides leaked through: %+v", cfg)
	}
}

func tooManyURLs() []string {
	out := make([]string, 21)
	for i := range out {
		out[i] = "https://example.com"
	}
	return out
}

// textFromResult joins all TextContent payloads from a tool result.
func textFromResult(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res == nil {
		t.Fatal("nil result")
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String()
}
