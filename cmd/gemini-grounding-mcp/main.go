// Command gemini-grounding-mcp runs an MCP stdio server that exposes
// gemini_web_search and gemini_web_fetch tools, backed by the Gemini API
// google_search and url_context grounding tools.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/acoderacom/gemini-grounding-mcp-go/internal/mcpserver"
	"github.com/acoderacom/gemini-grounding-mcp-go/internal/version"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/genai"
)

const serverName = "gemini-grounding-mcp"

// envConfig holds parsed env settings.
type envConfig struct {
	APIKey  string
	Model   string
	Timeout time.Duration
}

func main() {
	if err := run(os.Getenv); err != nil {
		log.Fatalf("[%s] fatal: %v", serverName, err)
	}
}

// run executes the server using getenv to read configuration.
// getenv is injectable so tests can drive env without touching the process.
func run(getenv func(string) string) error {
	cfg, err := loadConfig(getenv)
	if err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  cfg.APIKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return fmt.Errorf("init genai client: %w", err)
	}

	gen := mcpserver.WithRetry(client.Models, mcpserver.DefaultRetry())

	srv := mcpserver.New(gen, &mcp.Implementation{
		Name:    serverName,
		Version: version.Version,
	},
		mcpserver.WithModel(cfg.Model),
		mcpserver.WithTimeout(cfg.Timeout),
	)

	fmt.Fprintf(os.Stderr, "[%s] v%s starting (model=%s, commit=%s)\n",
		serverName, version.Version, cfg.Model, version.GitCommit)

	if err := srv.Run(ctx, &mcp.StdioTransport{}); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil
		}
		return fmt.Errorf("server run: %w", err)
	}
	return nil
}

// loadConfig reads env via getenv and validates settings.
func loadConfig(getenv func(string) string) (envConfig, error) {
	cfg := envConfig{
		Model:   mcpserver.DefaultModel,
		Timeout: mcpserver.DefaultTimeout,
	}

	cfg.APIKey = getenv("GEMINI_API_KEY")
	if cfg.APIKey == "" {
		return cfg, fmt.Errorf("GEMINI_API_KEY missing. Get one at https://aistudio.google.com/app/apikey")
	}

	if v := getenv("GEMINI_MODEL"); v != "" {
		cfg.Model = v
	}

	if raw := getenv("GEMINI_TIMEOUT_MS"); raw != "" {
		ms, err := strconv.Atoi(raw)
		if err != nil || ms <= 0 {
			return cfg, fmt.Errorf("invalid GEMINI_TIMEOUT_MS=%q: %w", raw, err)
		}
		cfg.Timeout = time.Duration(ms) * time.Millisecond
	}

	return cfg, nil
}
