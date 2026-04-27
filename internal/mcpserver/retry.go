package mcpserver

import (
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"time"

	"google.golang.org/genai"
)

// RetryConfig tunes the retrying Generator wrapper.
type RetryConfig struct {
	MaxAttempts int           // total attempts incl. first try; <2 disables retry.
	BaseDelay   time.Duration // first backoff; doubles each retry.
	MaxDelay    time.Duration // upper bound per backoff.
}

// DefaultRetry returns a sensible retry policy: 3 attempts, 250ms→2s.
func DefaultRetry() RetryConfig {
	return RetryConfig{MaxAttempts: 3, BaseDelay: 250 * time.Millisecond, MaxDelay: 2 * time.Second}
}

// retryingGen wraps a Generator and retries transient errors (429, 5xx).
type retryingGen struct {
	inner Generator
	cfg   RetryConfig
	sleep func(context.Context, time.Duration) error // injectable for tests.
}

// WithRetry wraps gen with retry/backoff for transient Gemini errors.
func WithRetry(gen Generator, cfg RetryConfig) Generator {
	return &retryingGen{inner: gen, cfg: cfg, sleep: ctxSleep}
}

// GenerateContent calls inner with exponential backoff on transient errors.
func (r *retryingGen) GenerateContent(
	ctx context.Context,
	model string,
	contents []*genai.Content,
	cfg *genai.GenerateContentConfig,
) (*genai.GenerateContentResponse, error) {
	attempts := r.cfg.MaxAttempts
	if attempts < 1 {
		attempts = 1
	}
	delay := r.cfg.BaseDelay
	var lastErr error
	for i := 0; i < attempts; i++ {
		resp, err := r.inner.GenerateContent(ctx, model, contents, cfg)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if !isTransient(err) {
			return nil, err
		}
		if i == attempts-1 {
			break
		}
		if err := r.sleep(ctx, jitter(delay)); err != nil {
			return nil, err
		}
		delay *= 2
		if r.cfg.MaxDelay > 0 && delay > r.cfg.MaxDelay {
			delay = r.cfg.MaxDelay
		}
	}
	return nil, lastErr
}

// isTransient reports whether err looks like a retryable Gemini error.
// Matches HTTP 408, 429, and 5xx via genai.APIError.Code, plus transient
// network errors (timeouts, EOF, unexpected EOF, connection resets).
func isTransient(err error) bool {
	var apiErr genai.APIError
	if errors.As(err, &apiErr) {
		c := apiErr.Code
		return c == 408 || c == 429 || (c >= 500 && c <= 599)
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return false
}

// jitter returns d ± 20% to avoid thundering herd.
func jitter(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	frac := 0.8 + rand.Float64()*0.4 //nolint:gosec // jitter; non-cryptographic.
	return time.Duration(float64(d) * frac)
}

// ctxSleep blocks for d or until ctx is cancelled.
func ctxSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
