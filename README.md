# Gemini Grounding MCP

MCP stdio server exposing Gemini's Google Search and URL Context grounding as two tools. Single static Go binary.

## Tools

| Name | Input | Output |
|------|-------|--------|
| `gemini_web_search` | `{ query: string }` | Answer with `[n]` citations + `Sources:` list |
| `gemini_web_fetch` | `{ urls: string[] (≤20), prompt?: string }` | Processed answer with citations. Invalid URLs skipped with warning |

## Install

```bash
go install github.com/acoderacom/gemini-grounding-mcp-go/cmd/gemini-grounding-mcp@latest
```

Or `make build` (host) / `make build-all` (linux/darwin/windows × amd64/arm64) → `dist/`.

## Config

| Env | Default | Notes |
|-----|---------|-------|
| `GEMINI_API_KEY` | — | Required. https://aistudio.google.com/app/apikey |
| `GEMINI_MODEL` | `gemini-2.5-flash` | Any grounding-capable model |
| `GEMINI_TIMEOUT_MS` | `60000` | Per-request timeout |

## Client setup

```json
{
  "mcpServers": {
    "gemini-grounding": {
      "command": "gemini-grounding-mcp",
      "env": { "GEMINI_API_KEY": "..." }
    }
  }
}
```

## Behavior

- **Citations**: byte-accurate `[n]` markers at UTF-8 offsets from Gemini.
- **Retry**: 3 attempts, 250ms→2s exponential with ±20% jitter. Retryable: HTTP 408/429/5xx, `io.EOF`, `io.ErrUnexpectedEOF`, network timeouts.
- **Timeouts**: per-request `context.WithTimeout`. Deadline → `timed out after Xs`.
- **Validation**: non-http(s) and malformed URLs rejected upfront; dupes removed.
- **Shutdown**: SIGINT/SIGTERM → clean exit (no error).
- **Errors**: returned as `IsError: true` MCP results, not Go errors.

## Development

```bash
make install-tools     # air + golangci-lint
make dev               # live reload (air)
make lint fmt vet tidy
```

## Testing

`*_test.go` files live alongside source in same package (Go convention). Run:

```bash
make test              # all packages, -race + coverage.out
go test ./internal/mcpserver/ -run TestFetch -v
go tool cover -html=coverage.out
```

Fuzz targets:

```bash
go test -fuzz=FuzzValidateURLs   -fuzztime=30s ./internal/mcpserver/
go test -fuzz=FuzzApplyCitations -fuzztime=30s ./internal/grounding/
```

Coverage layout:
- `mcpserver/`: handler + retry + server wiring (mocked `Generator`)
- `grounding/`: citation byte-splicing (table-driven + fuzz)
- `cmd/`: env config parsing

## Layout

```
cmd/gemini-grounding-mcp/   main + env config
internal/mcpserver/         server, search/fetch handlers, retry
internal/grounding/         citation/sources renderer
internal/version/           build stamps
```

## License

See LICENSE.
