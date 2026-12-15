package fetch

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type countingLimiter struct {
	mu    sync.Mutex
	waits int
	err   error
}

func (l *countingLimiter) Wait(context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.waits++

	return l.err
}

func (l *countingLimiter) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.waits
}

func newTestClient(t *testing.T, baseURL string, limiter Limiter) *Client {
	t.Helper()

	c, err := New(Config{
		BaseURL:   baseURL,
		UserAgent: "genwish-test",
		Timeout:   5 * time.Second,
		Limiter:   limiter,
	})
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	return c
}

func TestGetJSON(t *testing.T) {
	t.Run("sends the request headers", func(t *testing.T) {
		var got http.Header

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.Header.Clone()
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		t.Cleanup(server.Close)

		if _, err := GetJSON[map[string]bool](
			context.Background(),
			newTestClient(t, server.URL, &countingLimiter{}),
			"danbooru",
			"/posts.json",
			nil,
		); err != nil {
			t.Fatalf("GetJSON() error: %v", err)
		}

		if ua := got.Get("User-Agent"); ua != "genwish-test" {
			t.Errorf("User-Agent = %q, want genwish-test", ua)
		}

		if accept := got.Get("Accept"); accept != "application/json" {
			t.Errorf("Accept = %q, want application/json", accept)
		}
	})

	t.Run("encodes the query", func(t *testing.T) {
		var gotQuery url.Values

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotQuery = r.URL.Query()
			_, _ = w.Write([]byte(`{}`))
		}))
		t.Cleanup(server.Close)

		query := url.Values{"tags": {"blue_eyes"}, "limit": {"3"}}
		if _, err := GetJSON[map[string]any](
			context.Background(),
			newTestClient(t, server.URL, &countingLimiter{}),
			"danbooru",
			"/posts.json",
			query,
		); err != nil {
			t.Fatalf("GetJSON() error: %v", err)
		}

		if got := gotQuery.Get("tags"); got != "blue_eyes" {
			t.Errorf("tags = %q, want blue_eyes", got)
		}

		if got := gotQuery.Get("limit"); got != "3" {
			t.Errorf("limit = %q, want 3", got)
		}
	})

	t.Run("retries and then succeeds", func(t *testing.T) {
		var calls int

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			if calls == 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte("slow down"))

				return
			}

			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		t.Cleanup(server.Close)

		limiter := &countingLimiter{}

		if _, err := GetJSON[map[string]bool](
			context.Background(),
			newTestClient(t, server.URL, limiter),
			"danbooru",
			"/posts.json",
			nil,
		); err != nil {
			t.Fatalf("GetJSON() error: %v", err)
		}

		if limiter.count() != 2 {
			t.Errorf("limiter waits = %d, want 2", limiter.count())
		}
	})

	t.Run("exhausts its retries", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("boom"))
		}))
		t.Cleanup(server.Close)

		limiter := &countingLimiter{}

		_, err := GetJSON[map[string]any](
			context.Background(),
			newTestClient(t, server.URL, limiter),
			"danbooru",
			"/posts.json",
			nil,
		)
		if err == nil {
			t.Fatal("GetJSON() error = nil, want an error")
		}

		var httpErr *HTTPError
		if !errors.As(err, &httpErr) {
			t.Fatalf("error = %v, want an *HTTPError", err)
		}

		if httpErr.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("StatusCode = %d, want 503", httpErr.StatusCode)
		}

		if limiter.count() != maxAttempts {
			t.Errorf("limiter waits = %d, want %d", limiter.count(), maxAttempts)
		}

		for _, want := range []string{"danbooru", "/posts.json", "503", "boom"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not contain %q", err.Error(), want)
			}
		}
	})

	t.Run("includes the error body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"message":"You cannot search for more than 2 tags at a time."}`))
		}))
		t.Cleanup(server.Close)

		client, err := New(Config{
			BaseURL:   server.URL,
			UserAgent: "genwish-test",
			Timeout:   5 * time.Second,
			Limiter:   &countingLimiter{},
		})
		if err != nil {
			t.Fatalf("New() error: %v", err)
		}

		_, err = GetJSON[map[string]any](context.Background(), client, "danbooru", "/posts.json", nil)
		if err == nil {
			t.Fatal("GetJSON() error = nil, want an error")
		}

		for _, want := range []string{"422", "more than 2 tags"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not contain %q", err.Error(), want)
			}
		}
	})

	t.Run("bounds the error body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(strings.Repeat("a", 10_000)))
		}))
		t.Cleanup(server.Close)

		_, err := GetJSON[map[string]any](
			context.Background(),
			newTestClient(t, server.URL, &countingLimiter{}),
			"danbooru",
			"/x",
			nil,
		)
		if err == nil {
			t.Fatal("GetJSON() error = nil, want an error")
		}

		var httpErr *HTTPError
		if !errors.As(err, &httpErr) {
			t.Fatalf("error = %v, want an *HTTPError", err)
		}

		if len(httpErr.Body) >= 10_000 {
			t.Errorf("body length = %d, want it bounded", len(httpErr.Body))
		}
	})

	t.Run("does not retry a non-retryable status", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		t.Cleanup(server.Close)

		limiter := &countingLimiter{}

		_, err := GetJSON[map[string]any](
			context.Background(),
			newTestClient(t, server.URL, limiter),
			"danbooru",
			"/posts.json",
			nil,
		)
		if err == nil {
			t.Fatal("GetJSON() error = nil, want an error")
		}

		if limiter.count() != 1 {
			t.Errorf("limiter waits = %d, want 1 for a non-retryable status", limiter.count())
		}
	})

	t.Run("honors the context deadline", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(200 * time.Millisecond)
			_, _ = w.Write([]byte(`{}`))
		}))
		t.Cleanup(server.Close)

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()

		_, err := GetJSON[map[string]any](
			ctx,
			newTestClient(t, server.URL, &countingLimiter{}),
			"danbooru",
			"/posts.json",
			nil,
		)
		if err == nil {
			t.Fatal("GetJSON() error = nil, want an error")
		}

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error = %v, want it to wrap context.DeadlineExceeded", err)
		}
	})

	t.Run("reports a typed body error for non-JSON", func(t *testing.T) {
		tests := map[string]struct {
			contentType string
			body        string
			wantReason  string
			wantBody    string
		}{
			"html": {
				contentType: "text/html",
				body:        "<html>Access Restricted</html>",
				wantReason:  "HTML",
				wantBody:    "Access Restricted",
			},
			"xml": {
				contentType: "text/xml",
				body:        "<tags type=\"array\"></tags>",
				wantReason:  "HTML or XML",
				wantBody:    "<tags",
			},
			"json string": {
				contentType: "application/json",
				body:        `"Missing authentication. Go to the API host for more information"`,
				wantReason:  "upstream message",
				wantBody:    "Missing authentication",
			},
			"plain text": {
				contentType: "text/plain",
				body:        "404 page not found",
				wantReason:  "non-JSON",
				wantBody:    "404 page not found",
			},
		}

		for name, tt := range tests {
			t.Run(name, func(t *testing.T) {
				server := httptest.NewServer(
					http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						w.Header().Set("Content-Type", tt.contentType)
						_, _ = w.Write([]byte(tt.body))
					}),
				)
				t.Cleanup(server.Close)

				_, err := GetJSON[map[string]any](
					context.Background(),
					newTestClient(t, server.URL, &countingLimiter{}),
					"upstream",
					"/index.php",
					nil,
				)
				if err == nil {
					t.Fatal("GetJSON() error = nil, want a body error")
				}

				var bodyErr *BodyError
				if !errors.As(err, &bodyErr) {
					t.Fatalf("error = %v, want a *BodyError", err)
				}

				if bodyErr.StatusCode != http.StatusOK {
					t.Errorf("StatusCode = %d, want 200", bodyErr.StatusCode)
				}

				for _, want := range []string{"upstream", "/index.php", "200", tt.wantReason, tt.wantBody} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error %q does not contain %q", err.Error(), want)
					}
				}
			})
		}
	})

	t.Run("decodes a large JSON body in full", func(t *testing.T) {
		items := make([]string, 0, 200)

		for i := 0; i < 200; i++ {
			items = append(
				items,
				fmt.Sprintf(`{"id":%d,"tags":"alpha beta gamma delta epsilon zeta eta theta"}`, i),
			)
		}

		body := fmt.Sprintf("[%s]", strings.Join(items, ","))
		if len(body) <= maxBodyExcerpt {
			t.Fatalf(
				"fixture is %d bytes, want it above the %d-byte excerpt bound",
				len(body),
				maxBodyExcerpt,
			)
		}

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(server.Close)

		posts, err := GetJSON[[]map[string]any](
			context.Background(),
			newTestClient(t, server.URL, &countingLimiter{}),
			"danbooru",
			"/posts.json",
			nil,
		)
		if err != nil {
			t.Fatalf("GetJSON() error: %v, want a large body to decode in full", err)
		}

		if len(posts) != 200 {
			t.Errorf("posts = %d, want 200", len(posts))
		}
	})

	t.Run("reports a body error for the wrong shape", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`["not", "an", "object"]`))
		}))
		t.Cleanup(server.Close)

		_, err := GetJSON[map[string]any](
			context.Background(),
			newTestClient(t, server.URL, &countingLimiter{}),
			"upstream",
			"/index.php",
			nil,
		)
		if err == nil {
			t.Fatal("GetJSON() error = nil, want a body error")
		}

		var bodyErr *BodyError
		if !errors.As(err, &bodyErr) {
			t.Fatalf("error = %v, want a *BodyError", err)
		}

		if !strings.Contains(err.Error(), "expected JSON shape") {
			t.Errorf("error = %q, want it to describe the shape mismatch", err.Error())
		}
	})
}

func TestNew(t *testing.T) {
	t.Run("rejects bad config", func(t *testing.T) {
		cases := map[string]Config{
			"relative":    {BaseURL: "example.com/path", Limiter: &countingLimiter{}},
			"file":        {BaseURL: "file:///x", Limiter: &countingLimiter{}},
			"nil limiter": {BaseURL: "https://example.com"},
		}

		for name, cfg := range cases {
			t.Run(name, func(t *testing.T) {
				if _, err := New(cfg); err == nil {
					t.Fatalf("New(%+v) error = nil, want an error", cfg)
				}
			})
		}

		if _, err := New(Config{BaseURL: "https://example.com", Limiter: &countingLimiter{}}); err != nil {
			t.Fatalf("New() error: %v", err)
		}
	})
}

func TestProxy(t *testing.T) {
	t.Run("routes requests through the proxy", func(t *testing.T) {
		var gotHost, gotPath string

		proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotHost = r.Host
			gotPath = r.URL.Path
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		t.Cleanup(proxyServer.Close)

		client, err := New(Config{
			BaseURL:   "http://danbooru.invalid",
			UserAgent: "genwish-test",
			Timeout:   5 * time.Second,
			Limiter:   &countingLimiter{},
			ProxyURL:  proxyServer.URL,
		})
		if err != nil {
			t.Fatalf("New() error: %v", err)
		}

		got, err := GetJSON[map[string]bool](
			context.Background(),
			client,
			"danbooru",
			"/tags.json",
			nil,
		)
		if err != nil {
			t.Fatalf("GetJSON() error: %v", err)
		}

		if !got["ok"] {
			t.Errorf("response = %v, want ok", got)
		}

		if gotHost != "danbooru.invalid" || gotPath != "/tags.json" {
			t.Errorf("proxy saw host %q path %q, want danbooru.invalid /tags.json", gotHost, gotPath)
		}
	})

	t.Run("rejects an invalid proxy", func(t *testing.T) {
		_, err := New(Config{
			BaseURL:  "http://danbooru.invalid",
			Limiter:  &countingLimiter{},
			ProxyURL: "socks5://127.0.0.1:1080",
		})
		if err == nil || !strings.Contains(err.Error(), "proxy") {
			t.Errorf("New() error = %v, want the invalid proxy rejected", err)
		}
	})
}
