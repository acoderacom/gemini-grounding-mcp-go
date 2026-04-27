package main

import (
	"strings"
	"testing"
	"time"

	"github.com/acoderacom/gemini-grounding-mcp-go/internal/mcpserver"
)

func TestLoadConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		env      map[string]string
		wantErr  string
		wantCfg  envConfig
		checkCfg bool
	}{
		{
			name:    "missing api key",
			env:     map[string]string{},
			wantErr: "GEMINI_API_KEY missing",
		},
		{
			name:    "bad timeout",
			env:     map[string]string{"GEMINI_API_KEY": "k", "GEMINI_TIMEOUT_MS": "abc"},
			wantErr: "invalid GEMINI_TIMEOUT_MS",
		},
		{
			name:    "negative timeout",
			env:     map[string]string{"GEMINI_API_KEY": "k", "GEMINI_TIMEOUT_MS": "-5"},
			wantErr: "invalid GEMINI_TIMEOUT_MS",
		},
		{
			name:     "defaults",
			env:      map[string]string{"GEMINI_API_KEY": "k"},
			wantCfg:  envConfig{APIKey: "k", Model: mcpserver.DefaultModel, Timeout: mcpserver.DefaultTimeout},
			checkCfg: true,
		},
		{
			name: "all overrides",
			env: map[string]string{
				"GEMINI_API_KEY":    "k",
				"GEMINI_MODEL":      "gemini-pro",
				"GEMINI_TIMEOUT_MS": "5000",
			},
			wantCfg:  envConfig{APIKey: "k", Model: "gemini-pro", Timeout: 5 * time.Second},
			checkCfg: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			getenv := func(k string) string { return tt.env[k] }
			cfg, err := loadConfig(getenv)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want contains %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if tt.checkCfg && cfg != tt.wantCfg {
				t.Errorf("cfg = %+v, want %+v", cfg, tt.wantCfg)
			}
		})
	}
}

func TestRunMissingAPIKey(t *testing.T) {
	t.Parallel()
	err := run(func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "GEMINI_API_KEY missing") {
		t.Fatalf("err = %v, want missing-api-key", err)
	}
}
