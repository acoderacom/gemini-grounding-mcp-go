// Package version exposes build-time metadata injected via -ldflags.
package version

// Build-time variables. Defaults are overridden via:
//
//	go build -ldflags "-X .../version.Version=... -X .../version.GitCommit=... -X .../version.BuildTime=..."
var (
	Version   = "dev"
	GitCommit = "none"
	BuildTime = "unknown"
)
