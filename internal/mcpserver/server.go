// Package mcpserver wires the MCP server, registering the gemini_web_search
// and gemini_web_fetch tools backed by a Generator (typically *genai.Models).
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/genai"
)

// DefaultModel is the Gemini model used when no override is supplied.
const DefaultModel = "gemini-2.5-flash"

// DefaultTimeout bounds each Gemini request.
const DefaultTimeout = 60 * time.Second

// Generator is the subset of genai.Models that this package depends on.
// Accept the interface so handlers can be unit-tested with a fake.
type Generator interface {
	GenerateContent(
		ctx context.Context,
		model string,
		contents []*genai.Content,
		cfg *genai.GenerateContentConfig,
	) (*genai.GenerateContentResponse, error)
}

// Compile-time assertion: *genai.Models satisfies Generator.
var _ Generator = (*genai.Models)(nil)

// Config holds runtime tunables for the MCP server.
type Config struct {
	Model   string
	Timeout time.Duration
}

// Option mutates a Config.
type Option func(*Config)

// WithModel overrides the Gemini model name.
func WithModel(model string) Option {
	return func(c *Config) {
		if model != "" {
			c.Model = model
		}
	}
}

// WithTimeout overrides the per-request timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Config) {
		if d > 0 {
			c.Timeout = d
		}
	}
}

// New builds an MCP server with both gemini tools registered.
// gen is required; impl supplies the server name and version.
func New(gen Generator, impl *mcp.Implementation, opts ...Option) *mcp.Server {
	cfg := Config{Model: DefaultModel, Timeout: DefaultTimeout}
	for _, opt := range opts {
		opt(&cfg)
	}

	srv := mcp.NewServer(impl, nil)
	registerSearch(srv, gen, cfg)
	registerFetch(srv, gen, cfg)
	return srv
}

// textResult wraps a single text payload as a tool result.
func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}
}

// errorResult wraps an error message and marks the result as an error.
func errorResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
		IsError: true,
	}
}

// formatGenErr renders a GenerateContent error with a clear timeout branch.
func formatGenErr(op string, err error, timeout time.Duration) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("Error during %s: timed out after %s", op, timeout)
	}
	return fmt.Sprintf("Error during %s: %s", op, err.Error())
}
