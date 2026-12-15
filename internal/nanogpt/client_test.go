package nanogpt

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const testKey = "nano-key-123"

func newTestClient(t *testing.T, baseURL string) *Client {
	t.Helper()

	c, err := New(Config{APIKey: testKey, BaseURL: baseURL})
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	return c
}

type recordedRequest struct {
	method  string
	path    string
	query   url.Values
	headers http.Header
	body    map[string]any
}

func recordingServer(
	t *testing.T,
	response string,
	status int,
) (*httptest.Server, *recordedRequest) {
	t.Helper()

	rec := &recordedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.method = r.Method
		rec.path = r.URL.Path
		rec.query = r.URL.Query()
		rec.headers = r.Header.Clone()

		// A request that carries no body, as the GET endpoints send, is not a failure to decode.
		if err := json.NewDecoder(r.Body).Decode(&rec.body); err != nil && !errors.Is(err, io.EOF) {
			t.Errorf("decode request body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)

		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(srv.Close)

	return srv, rec
}

func (r *recordedRequest) assertHeader(t *testing.T, name, want string) {
	t.Helper()

	if got := r.headers.Get(name); got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}

func (r *recordedRequest) assertBody(t *testing.T, key string, want any) {
	t.Helper()

	got, ok := r.body[key]
	if !ok {
		t.Fatalf("body has no %q: %v", key, r.body)
	}

	if got != want {
		t.Errorf("body[%q] = %v, want %v", key, got, want)
	}
}

func (r *recordedRequest) assertBodyNumber(t *testing.T, key string, want float64) {
	t.Helper()

	got, ok := r.body[key]
	if !ok {
		t.Fatalf("body has no %q: %v", key, r.body)
	}

	if number, ok := got.(float64); !ok || number != want {
		t.Errorf("body[%q] = %v, want %v", key, got, want)
	}
}

func (r *recordedRequest) assertBodyOmits(t *testing.T, key string) {
	t.Helper()

	if got, ok := r.body[key]; ok && got != nil {
		t.Errorf("body[%q] = %v, want it omitted", key, got)
	}
}

func TestNew(t *testing.T) {
	t.Run("rejects a missing key", func(t *testing.T) {
		if _, err := New(Config{BaseURL: "http://127.0.0.1:1"}); !errors.Is(err, ErrNoAPIKey) {
			t.Errorf("New() error = %v, want ErrNoAPIKey", err)
		}
	})

	t.Run("allows a missing key when a proxy is configured", func(t *testing.T) {
		c, err := New(Config{ProxyURL: "http://127.0.0.1:8080"})
		if err != nil {
			t.Fatalf("New() error: %v", err)
		}

		if c.apiKey != "" {
			t.Errorf("apiKey = %q, want empty", c.apiKey)
		}
	})

	t.Run("rejects an invalid proxy", func(t *testing.T) {
		if _, err := New(Config{ProxyURL: "socks5://127.0.0.1:1080"}); err == nil {
			t.Error("New() error = nil, want the invalid proxy rejected")
		}
	})

	t.Run("applies the default base URL", func(t *testing.T) {
		c, err := New(Config{APIKey: testKey})
		if err != nil {
			t.Fatalf("New() error: %v", err)
		}

		if c.baseURL != DefaultBaseURL {
			t.Errorf("baseURL = %q, want %q", c.baseURL, DefaultBaseURL)
		}
	})

	t.Run("trims a trailing slash", func(t *testing.T) {
		c, err := New(Config{APIKey: testKey, BaseURL: "http://198.51.100.7:8080/"})
		if err != nil {
			t.Fatalf("New() error: %v", err)
		}

		if c.baseURL != "http://198.51.100.7:8080" {
			t.Errorf("baseURL = %q, want the trailing slash dropped", c.baseURL)
		}
	})
}

func TestProxyRequests(t *testing.T) {
	type seenRequest struct {
		path   string
		header http.Header
	}

	requests := make(chan seenRequest, 4)

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- seenRequest{path: r.URL.Path, header: r.Header.Clone()}

		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case balancePath:
			_, _ = w.Write([]byte(`{"usd_balance":"1.5","nano_balance":"2"}`))
		case "/api/v1/image-models":
			_, _ = w.Write([]byte(`{"data":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(proxy.Close)

	client, err := New(Config{BaseURL: "http://nano.invalid", ProxyURL: proxy.URL})
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	if _, err := client.CheckBalance(context.Background()); err != nil {
		t.Fatalf("CheckBalance() error: %v", err)
	}

	balanceRequest := <-requests
	if balanceRequest.path != balancePath {
		t.Errorf("balance path = %q, want %q", balanceRequest.path, balancePath)
	}

	if got := balanceRequest.header.Get("x-api-key"); got != "" {
		t.Errorf("balance x-api-key = %q, want it omitted", got)
	}

	if got := balanceRequest.header.Get("Authorization"); got != "" {
		t.Errorf("balance Authorization = %q, want it omitted", got)
	}

	if _, err := client.Models(context.Background(), ModelKindImage); err != nil {
		t.Fatalf("Models() error: %v", err)
	}

	modelsRequest := <-requests
	if modelsRequest.path != "/api/v1/image-models" {
		t.Errorf("models path = %q, want /api/v1/image-models", modelsRequest.path)
	}

	if got := modelsRequest.header.Get("Authorization"); got != "" {
		t.Errorf("models Authorization = %q, want it omitted", got)
	}

	if got := modelsRequest.header.Get("x-api-key"); got != "" {
		t.Errorf("models x-api-key = %q, want it omitted", got)
	}
}

func TestProxyFailure(t *testing.T) {
	client, err := New(Config{BaseURL: "http://nano.invalid", ProxyURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	_, err = client.CheckBalance(context.Background())
	if err == nil || !strings.Contains(err.Error(), "request via proxy") {
		t.Errorf("CheckBalance() error = %v, want the proxy failure named", err)
	}
}
