package novelai

import (
	"context"
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"

	"golang.org/x/time/rate"
)

// Options configures rate limiting, request timeout and incremental backoff for NovelAI API calls.
// The zero value disables throttling and retries; use DefaultOptions for production defaults.
type Options struct {
	RateLimit float64
	Burst     int
	Timeout   time.Duration
	Backoff   BackoffOptions
}

// BackoffOptions controls incremental exponential backoff for transient NovelAI failures.
type BackoffOptions struct {
	Enabled    bool
	Initial    time.Duration
	Max        time.Duration
	Multiplier float64
	MaxRetries int
	Jitter     float64
}

// DefaultOptions returns the built-in NovelAI request defaults (0.33 requests/second, exponential
// backoff from 2s to 120s for up to 8 retries with 20% jitter).
func DefaultOptions() Options {
	return Options{
		RateLimit: 0.33,
		Burst:     1,
		Timeout:   180 * time.Second,
		Backoff: BackoffOptions{
			Enabled:    true,
			Initial:    2 * time.Second,
			Max:        120 * time.Second,
			Multiplier: 2,
			MaxRetries: 8,
			Jitter:     0.2,
		},
	}
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}

	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) applyOptions(opts Options) {
	if opts.RateLimit > 0 && opts.Burst > 0 {
		c.limiter = rate.NewLimiter(rate.Limit(opts.RateLimit), opts.Burst)
	}

	if opts.Timeout > 0 {
		c.http.Timeout = opts.Timeout
	}

	c.backoff = opts.Backoff
	c.sleep = sleepContext
}

func isRetryableStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests,
		http.StatusRequestTimeout,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// retryDelay computes the exponential delay for retry number attempt (0-based) with jitter and the
// server's Retry-After header when present.
func (c *Client) retryDelay(attempt int, retryAfter time.Duration) time.Duration {
	b := c.backoff
	if b.Initial <= 0 {
		return retryAfter
	}

	multiplier := b.Multiplier
	if multiplier < 1 {
		multiplier = 1
	}

	delay := float64(b.Initial) * math.Pow(multiplier, float64(attempt))
	if maxDelay := float64(b.Max); maxDelay > 0 && delay > maxDelay {
		delay = maxDelay
	}

	if b.Jitter > 0 {
		factor := 1 + (rand.Float64()*2-1)*b.Jitter
		delay *= factor
	}

	if maxDelay := float64(b.Max); maxDelay > 0 && delay > maxDelay {
		delay = maxDelay
	}

	d := time.Duration(delay)
	if retryAfter > d {
		d = retryAfter
	}

	return d
}

func retryAfterDuration(resp *http.Response) time.Duration {
	raw := resp.Header.Get("Retry-After")
	if raw == "" {
		return 0
	}

	if seconds, err := strconv.Atoi(raw); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}

	if when, err := http.ParseTime(raw); err == nil {
		if d := time.Until(when); d > 0 {
			return d
		}
	}

	return 0
}

// doRequest performs one HTTP request with rate limiting and incremental backoff for retryable
// statuses and transient transport errors. newReq must build a fresh request for each attempt.
func (c *Client) doRequest(
	ctx context.Context,
	label string,
	newReq func() (*http.Request, error),
) (*http.Response, error) {
	attempt := 0
	for {
		if c.limiter != nil {
			if err := c.limiter.Wait(ctx); err != nil {
				return nil, err
			}
		}

		req, err := newReq()
		if err != nil {
			return nil, err
		}

		resp, err := c.http.Do(req)
		if err != nil {
			if c.canRetry(attempt) && ctx.Err() == nil {
				delay := c.retryDelay(attempt, 0)
				attempt++
				if sleepErr := c.sleep(ctx, delay); sleepErr != nil {
					return nil, sleepErr
				}
				continue
			}

			return nil, err
		}

		if isRetryableStatus(resp.StatusCode) && c.canRetry(attempt) {
			delay := c.retryDelay(attempt, retryAfterDuration(resp))
			_ = resp.Body.Close()
			attempt++
			if sleepErr := c.sleep(ctx, delay); sleepErr != nil {
				return nil, sleepErr
			}
			continue
		}

		return resp, nil
	}
}

func (c *Client) canRetry(attempt int) bool {
	return c.backoff.Enabled && attempt < c.backoff.MaxRetries
}
