package utils

import (
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestIsHTTP(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"an http URL", "http://example.com", true},
		{"an https URL", "https://example.com/path", true},
		{"a protocol-relative URL", "//example.com", false},
		{"a relative path", "/relative", false},
		{"a non-HTTP scheme", "ftp://example.com", false},
		{"an empty string", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsHTTP(tt.in); got != tt.want {
				t.Errorf("IsHTTP(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseProxyURL(t *testing.T) {
	t.Run("accepts an http proxy", func(t *testing.T) {
		u, err := ParseProxyURL("  http://127.0.0.1:8080  ")
		if err != nil {
			t.Fatalf("ParseProxyURL() error: %v", err)
		}

		if u.String() != "http://127.0.0.1:8080" {
			t.Errorf("URL = %q, want http://127.0.0.1:8080", u)
		}
	})

	t.Run("accepts an https proxy with credentials", func(t *testing.T) {
		u, err := ParseProxyURL("https://user:pass@proxy.example:8443")
		if err != nil {
			t.Fatalf("ParseProxyURL() error: %v", err)
		}

		username := u.User.Username()
		password, ok := u.User.Password()
		if username != "user" || !ok || password != "pass" {
			t.Errorf("userinfo = %q/%q/%v, want user and pass", username, password, ok)
		}
	})

	t.Run("redacts credentials in validation errors", func(t *testing.T) {
		_, err := ParseProxyURL("socks5://user:secret@proxy.example:1080")
		if err == nil {
			t.Fatal("ParseProxyURL() error = nil, want the invalid scheme")
		}

		if strings.Contains(err.Error(), "secret") {
			t.Errorf("ParseProxyURL() error leaked the password: %v", err)
		}
	})

	tests := []struct {
		name    string
		raw     string
		wantErr string
	}{
		{name: "rejects an empty URL", raw: " ", wantErr: "empty"},
		{name: "rejects a missing scheme", raw: "127.0.0.1:8080", wantErr: "http or https"},
		{name: "rejects another scheme", raw: "socks5://127.0.0.1:1080", wantErr: "http or https"},
		{name: "rejects a missing host", raw: "http://:8080", wantErr: "host"},
		{name: "rejects malformed input", raw: "http://[::1", wantErr: "proxy URL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseProxyURL(tt.raw)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("ParseProxyURL() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestNewHTTPClient(t *testing.T) {
	t.Run("routes requests through the proxy", func(t *testing.T) {
		var gotHost, gotPath string

		proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotHost = r.Host
			gotPath = r.URL.Path
			_, _ = w.Write([]byte("proxied"))
		}))
		t.Cleanup(proxyServer.Close)

		client, err := NewHTTPClient(proxyServer.URL, 0)
		if err != nil {
			t.Fatalf("NewHTTPClient() error: %v", err)
		}

		resp, err := client.Get("http://upstream.invalid/some/path")
		if err != nil {
			t.Fatalf("Get() error: %v", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("ReadAll() error: %v", err)
		}

		if string(body) != "proxied" {
			t.Errorf("body = %q, want proxied", body)
		}

		if gotHost != "upstream.invalid" || gotPath != "/some/path" {
			t.Errorf("proxy saw host %q path %q, want upstream.invalid /some/path", gotHost, gotPath)
		}
	})

	t.Run("sends proxy credentials", func(t *testing.T) {
		const username = "user"
		const password = "p@ss:word" // betterleaks:allow

		wantAuth := "Basic " + base64.StdEncoding.EncodeToString(
			[]byte(username+":"+password),
		)

		proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("Proxy-Authorization"); got != wantAuth {
				w.WriteHeader(http.StatusProxyAuthRequired)
				_, _ = w.Write([]byte("bad proxy credentials"))

				return
			}

			_, _ = w.Write([]byte("authenticated"))
		}))
		t.Cleanup(proxyServer.Close)

		proxyURL, err := url.Parse(proxyServer.URL)
		if err != nil {
			t.Fatalf("Parse() error: %v", err)
		}

		proxyURL.User = url.UserPassword(username, password)

		client, err := NewHTTPClient(proxyURL.String(), 0)
		if err != nil {
			t.Fatalf("NewHTTPClient() error: %v", err)
		}

		resp, err := client.Get("http://upstream.invalid/")
		if err != nil {
			t.Fatalf("Get() error: %v", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("ReadAll() error: %v", err)
		}

		if string(body) != "authenticated" {
			t.Errorf("body = %q, want authenticated", body)
		}
	})

	t.Run("reports an unreachable proxy", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("Listen() error: %v", err)
		}

		proxyURL := "http://" + ln.Addr().String()
		_ = ln.Close()

		client, err := NewHTTPClient(proxyURL, 0)
		if err != nil {
			t.Fatalf("NewHTTPClient() error: %v", err)
		}

		_, err = client.Get("http://upstream.invalid/")
		if err == nil {
			t.Fatal("Get() error = nil, want the proxy failure")
		}

		if !strings.Contains(err.Error(), "request via proxy "+proxyURL+" failed") {
			t.Errorf("Get() error = %v, want the proxy URL named", err)
		}

		if !strings.Contains(err.Error(), "connection refused") {
			t.Errorf("Get() error = %v, want the underlying connection failure", err)
		}
	})

	t.Run("reports proxy authentication failure", func(t *testing.T) {
		proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusProxyAuthRequired)
			_, _ = w.Write([]byte("proxy requires credentials"))
		}))
		t.Cleanup(proxyServer.Close)

		client, err := NewHTTPClient(proxyServer.URL, 0)
		if err != nil {
			t.Fatalf("NewHTTPClient() error: %v", err)
		}

		_, err = client.Get("http://upstream.invalid/")
		if err == nil || !strings.Contains(err.Error(), "HTTP 407") ||
			!strings.Contains(err.Error(), "proxy requires credentials") {
			t.Errorf("Get() error = %v, want the proxy 407 explained", err)
		}
	})
}
