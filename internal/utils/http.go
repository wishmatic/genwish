package utils

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func IsHTTP(s string) bool {
	u, err := url.Parse(s)

	return err == nil && (u.Scheme == "http" || u.Scheme == "https")
}

// ParseProxyURL validates an HTTP proxy URL.
//
// Proxy URLs are used as written, so only http and https are accepted and a host is required.
// Userinfo in the URL is proxy authentication in the standard "user:password@" form.
func ParseProxyURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("proxy URL is empty")
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf(
			"proxy URL %q must be an http or https URL: %w",
			redactProxyInput(trimmed),
			err,
		)
	}

	if scheme := strings.ToLower(u.Scheme); scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("proxy URL %s must use http or https", u.Redacted())
	}

	if u.Hostname() == "" {
		return nil, fmt.Errorf("proxy URL %s is missing a host", u.Redacted())
	}

	return u, nil
}

// redactProxyInput removes any userinfo from a proxy URL that did not parse, so an error message
// never prints a proxy password.
func redactProxyInput(raw string) string {
	schemeEnd := strings.Index(raw, "://")
	if schemeEnd < 0 {
		return raw
	}

	authority := raw[schemeEnd+3:]
	if authorityEnd := strings.IndexAny(authority, "/?#"); authorityEnd >= 0 {
		authority = authority[:authorityEnd]
	}

	at := strings.LastIndex(authority, "@")
	if at < 0 {
		return raw
	}

	return raw[:schemeEnd+3] + "xxxxx@" + raw[schemeEnd+3+at+1:]
}

type proxyTransport struct {
	proxy *url.URL
	next  http.RoundTripper
}

func (t *proxyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, err
		}

		return nil, fmt.Errorf("request via proxy %s failed: %w", t.proxy.Redacted(), err)
	}

	if resp.StatusCode == http.StatusProxyAuthRequired {
		body := ReadLimited(resp.Body)
		_ = resp.Body.Close()

		if body != "" {
			return nil, fmt.Errorf(
				"request via proxy %s failed: HTTP 407 Proxy Authentication Required: %s",
				t.proxy.Redacted(),
				body,
			)
		}

		return nil, fmt.Errorf(
			"request via proxy %s failed: HTTP 407 Proxy Authentication Required",
			t.proxy.Redacted(),
		)
	}

	return resp, nil
}

// NewHTTPClient builds a client whose requests go through the configured HTTP proxy. Transport
// failures name the proxy so a missing or broken proxy is distinguishable from an upstream error.
func NewHTTPClient(proxyURL string, timeout time.Duration) (*http.Client, error) {
	proxy, err := ParseProxyURL(proxyURL)
	if err != nil {
		return nil, err
	}

	transport := &http.Transport{}
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	}

	transport.Proxy = http.ProxyURL(proxy)

	return &http.Client{
		Timeout: timeout,
		Transport: &proxyTransport{
			proxy: proxy,
			next:  transport,
		},
	}, nil
}

func FmtHTTPErr(method, path string, resp *http.Response) error {
	body := ReadLimited(resp.Body)

	if body != "" {
		return fmt.Errorf("%s %s returned HTTP %d: %s", method, path, resp.StatusCode, body)
	}

	return fmt.Errorf("%s %s returned HTTP %d", method, path, resp.StatusCode)
}
