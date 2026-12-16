package novelai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBackoffRetriesTransientStatuses(t *testing.T) {
	var calls atomic.Int32
	frame := encodeFrame(t, map[string]any{"event_type": "final", "image": []byte("png")})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("slow down"))
			return
		}
		_, _ = w.Write(frame)
	}))
	t.Cleanup(server.Close)

	client := NewWithOptions(server.URL, "k", Options{Backoff: BackoffOptions{
		Enabled: true, Initial: time.Second, Max: time.Minute, Multiplier: 2, MaxRetries: 3,
	}})
	var sleeps []time.Duration
	client.sleep = func(_ context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		return nil
	}

	images, err := client.txt2img(context.Background(), txt2imgRequest{Model: "m", Width: 512, Height: 512})
	if err != nil {
		t.Fatalf("txt2img() error: %v", err)
	}
	if len(images) != 1 || string(images[0]) != "png" {
		t.Fatalf("images = %q, want one png", images)
	}
	if calls.Load() != 3 {
		t.Errorf("calls = %d, want 3", calls.Load())
	}
	if len(sleeps) != 2 || sleeps[0] != time.Second || sleeps[1] != 2*time.Second {
		t.Errorf("sleeps = %v, want [1s 2s]", sleeps)
	}
}

func TestBackoffRespectsRetryAfter(t *testing.T) {
	var calls atomic.Int32
	frame := encodeFrame(t, map[string]any{"event_type": "final", "image": []byte("png")})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write(frame)
	}))
	t.Cleanup(server.Close)

	client := NewWithOptions(server.URL, "k", Options{Backoff: BackoffOptions{
		Enabled: true, Initial: time.Second, Max: time.Minute, Multiplier: 2, MaxRetries: 1,
	}})
	var slept time.Duration
	client.sleep = func(_ context.Context, d time.Duration) error {
		slept = d
		return nil
	}
	if _, err := client.txt2img(context.Background(), txt2imgRequest{Model: "m", Width: 512, Height: 512}); err != nil {
		t.Fatalf("txt2img() error: %v", err)
	}
	if slept != 7*time.Second {
		t.Errorf("slept = %v, want 7s", slept)
	}
}

func TestBackoffExhaustedReturnsHTTPError(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("limit"))
	}))
	t.Cleanup(server.Close)

	client := NewWithOptions(server.URL, "k", Options{Backoff: BackoffOptions{
		Enabled: true, Initial: time.Second, Max: time.Minute, Multiplier: 2, MaxRetries: 2,
	}})
	client.sleep = func(context.Context, time.Duration) error { return nil }

	_, err := client.txt2img(context.Background(), txt2imgRequest{Model: "m", Width: 512, Height: 512})
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("txt2img() error = %v, want HTTP 429", err)
	}
	if calls.Load() != 3 {
		t.Errorf("calls = %d, want 3 (initial + 2 retries)", calls.Load())
	}
}

func TestBackoffSkipsNonRetryableStatus(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	client := NewWithOptions(server.URL, "k", Options{Backoff: BackoffOptions{
		Enabled: true, Initial: time.Second, Max: time.Minute, Multiplier: 2, MaxRetries: 3,
	}})
	client.sleep = func(context.Context, time.Duration) error { return nil }

	if _, err := client.txt2img(context.Background(), txt2imgRequest{Model: "m", Width: 512, Height: 512}); err == nil {
		t.Fatal("txt2img() error = nil, want HTTP 500")
	}
	if calls.Load() != 1 {
		t.Errorf("calls = %d, want 1", calls.Load())
	}
}

func TestRateLimitWaitsAndHonorsContext(t *testing.T) {
	server, _ := newGenerateServer(t, encodeFrame(t, map[string]any{"event_type": "final", "image": []byte("png")}))
	client := NewWithOptions(server.URL, "k", Options{RateLimit: 1, Burst: 1})
	if client.limiter == nil {
		t.Fatal("limiter = nil, want a default-configured limiter")
	}
	if _, err := client.txt2img(context.Background(), txt2imgRequest{Model: "m", Width: 512, Height: 512}); err != nil {
		t.Fatalf("first txt2img() error: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := client.txt2img(ctx, txt2imgRequest{Model: "m", Width: 512, Height: 512}); err == nil {
		t.Fatal("second txt2img() error = nil, want context deadline while rate-limited")
	}
}

func TestDefaultOptions(t *testing.T) {
	opts := DefaultOptions()
	if opts.RateLimit != 0.33 || opts.Burst != 1 || opts.Timeout != 180*time.Second {
		t.Errorf("rate options = %+v", opts)
	}
	if !opts.Backoff.Enabled || opts.Backoff.Initial != 2*time.Second || opts.Backoff.Max != 120*time.Second ||
		opts.Backoff.Multiplier != 2 || opts.Backoff.MaxRetries != 8 || opts.Backoff.Jitter != 0.2 {
		t.Errorf("backoff options = %+v", opts.Backoff)
	}
}
