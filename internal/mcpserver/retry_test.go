package mcpserver

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/genai"
)

// scriptedGen returns errors[i] on call i; if i >= len, returns last entry.
type scriptedGen struct {
	errs  []error
	resp  *genai.GenerateContentResponse
	calls int
}

func (s *scriptedGen) GenerateContent(
	_ context.Context,
	_ string,
	_ []*genai.Content,
	_ *genai.GenerateContentConfig,
) (*genai.GenerateContentResponse, error) {
	i := s.calls
	s.calls++
	if i >= len(s.errs) {
		return s.resp, nil
	}
	if s.errs[i] == nil {
		return s.resp, nil
	}
	return nil, s.errs[i]
}

func noSleep(context.Context, time.Duration) error { return nil }

func TestIsTransient(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"plain error", errors.New("boom"), false},
		{"400 not transient", genai.APIError{Code: 400}, false},
		{"401 not transient", genai.APIError{Code: 401}, false},
		{"408 transient", genai.APIError{Code: 408}, true},
		{"429 transient", genai.APIError{Code: 429}, true},
		{"500 transient", genai.APIError{Code: 500}, true},
		{"503 transient", genai.APIError{Code: 503}, true},
		{"599 transient", genai.APIError{Code: 599}, true},
		{"600 not transient", genai.APIError{Code: 600}, false},
		{"wrapped 503", &wrappedErr{genai.APIError{Code: 503}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isTransient(tc.err); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

type wrappedErr struct{ inner error }

func (w *wrappedErr) Error() string { return "wrapped: " + w.inner.Error() }
func (w *wrappedErr) Unwrap() error { return w.inner }

func TestRetrySucceedsAfterTransient(t *testing.T) {
	t.Parallel()
	resp := &genai.GenerateContentResponse{}
	s := &scriptedGen{
		errs: []error{genai.APIError{Code: 503}, genai.APIError{Code: 429}, nil},
		resp: resp,
	}
	r := &retryingGen{inner: s, cfg: RetryConfig{MaxAttempts: 3}, sleep: noSleep}
	got, err := r.GenerateContent(context.Background(), "m", nil, nil)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if got != resp {
		t.Errorf("resp mismatch")
	}
	if s.calls != 3 {
		t.Errorf("calls = %d, want 3", s.calls)
	}
}

func TestRetryStopsOnNonTransient(t *testing.T) {
	t.Parallel()
	s := &scriptedGen{errs: []error{genai.APIError{Code: 400}}}
	r := &retryingGen{inner: s, cfg: RetryConfig{MaxAttempts: 5}, sleep: noSleep}
	_, err := r.GenerateContent(context.Background(), "m", nil, nil)
	if err == nil {
		t.Fatal("want error")
	}
	if s.calls != 1 {
		t.Errorf("calls = %d, want 1 (no retry on 4xx)", s.calls)
	}
}

func TestRetryExhausted(t *testing.T) {
	t.Parallel()
	s := &scriptedGen{errs: []error{
		genai.APIError{Code: 503},
		genai.APIError{Code: 503},
		genai.APIError{Code: 503},
	}}
	r := &retryingGen{inner: s, cfg: RetryConfig{MaxAttempts: 3}, sleep: noSleep}
	_, err := r.GenerateContent(context.Background(), "m", nil, nil)
	if err == nil {
		t.Fatal("want error")
	}
	if s.calls != 3 {
		t.Errorf("calls = %d, want 3", s.calls)
	}
}

func TestRetryRespectsContextCancel(t *testing.T) {
	t.Parallel()
	s := &scriptedGen{errs: []error{genai.APIError{Code: 503}, genai.APIError{Code: 503}}}
	cancelled := func(ctx context.Context, _ time.Duration) error {
		return context.Canceled
	}
	r := &retryingGen{inner: s, cfg: RetryConfig{MaxAttempts: 5}, sleep: cancelled}
	_, err := r.GenerateContent(context.Background(), "m", nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestWithRetryWrapper(t *testing.T) {
	t.Parallel()
	resp := &genai.GenerateContentResponse{}
	s := &scriptedGen{resp: resp}
	gen := WithRetry(s, DefaultRetry())
	got, err := gen.GenerateContent(context.Background(), "m", nil, nil)
	if err != nil || got != resp {
		t.Errorf("got %v %v", got, err)
	}
}

func TestJitter(t *testing.T) {
	t.Parallel()
	if jitter(0) != 0 {
		t.Errorf("jitter(0) != 0")
	}
	d := 100 * time.Millisecond
	for i := 0; i < 100; i++ {
		j := jitter(d)
		if j < 80*time.Millisecond || j > 120*time.Millisecond {
			t.Errorf("jitter out of [80ms,120ms]: %v", j)
		}
	}
}

func TestCtxSleepCancel(t *testing.T) {
	t.Parallel()
	if err := ctxSleep(context.Background(), 0); err != nil {
		t.Errorf("zero d err: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ctxSleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want canceled", err)
	}
	if err := ctxSleep(context.Background(), 1*time.Millisecond); err != nil {
		t.Errorf("normal sleep err: %v", err)
	}
}
