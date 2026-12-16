// Package novelai is NovelAI's image generation API in two layers: Generate is the domain
// operation, and the unexported requests, parameters, and streaming under it are the client that
// speaks NovelAI's own API.
package novelai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"golang.org/x/time/rate"

	"github.com/wishmatic/genwish/internal/utils"
)

const (
	DefaultBaseURL = "https://image.novelai.net"
	generatePath   = "/ai/generate-image-stream"
)

type Client struct {
	baseURL    string
	apiKey     string
	http       *http.Client
	randomSeed func() uint32
	limiter    *rate.Limiter
	backoff    BackoffOptions
	sleep      func(context.Context, time.Duration) error
}

func New(baseURL, apiKey string) *Client {
	return NewWithOptions(baseURL, apiKey, Options{})
}

// NewWithOptions builds a client with rate limiting, timeout and retry backoff configured.
func NewWithOptions(baseURL, apiKey string, opts Options) *Client {
	client := &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		http:       &http.Client{},
		randomSeed: rand.Uint32,
		sleep:      sleepContext,
	}
	client.applyOptions(opts)

	return client
}

// NewWithProxy builds a client whose requests go through proxyURL.
//
// An empty key is allowed as the proxy can supply the credentials.
func NewWithProxy(baseURL, apiKey, proxyURL string) (*Client, error) {
	return NewWithProxyOptions(baseURL, apiKey, proxyURL, Options{})
}

// NewWithProxyOptions builds a proxied client with rate limiting, timeout and backoff configured.
func NewWithProxyOptions(baseURL, apiKey, proxyURL string, opts Options) (*Client, error) {
	client := NewWithOptions(baseURL, apiKey, opts)

	if strings.TrimSpace(proxyURL) == "" {
		return client, nil
	}

	httpClient, err := utils.NewHTTPClient(proxyURL, opts.Timeout)
	if err != nil {
		return nil, fmt.Errorf("novelai proxy: %w", err)
	}

	client.http = httpClient

	return client, nil
}

func (c *Client) generate(
	ctx context.Context,
	label string,
	payload map[string]any,
) ([][]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal %s payload: %w", label, err)
	}

	newReq := func() (*http.Request, error) {
		httpReq, err := http.NewRequestWithContext(
			ctx,
			http.MethodPost,
			fmt.Sprintf("%s%s", c.baseURL, generatePath),
			bytes.NewReader(body),
		)
		if err != nil {
			return nil, fmt.Errorf("build %s request: %w", label, err)
		}

		httpReq.Header.Set("Content-Type", "application/json")
		if c.apiKey != "" {
			httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))
		}

		return httpReq, nil
	}

	resp, err := c.doRequest(ctx, label, newReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("call %s: %w", label, err)
		}

		return nil, fmt.Errorf("call %s: %w", label, err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, utils.FmtHTTPErr(http.MethodPost, generatePath, resp)
	}

	image, err := decodeFinalImage(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}

	return [][]byte{image}, nil
}

func (c *Client) resolveSeed(requested int) uint32 {
	if requested < 0 {
		return c.randomSeed()
	}

	return uint32(requested)
}
