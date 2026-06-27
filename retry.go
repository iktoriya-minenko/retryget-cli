package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// RetryPolicy controls how many times a request is tried and how long the
// caller waits between attempts.
type RetryPolicy struct {
	Attempts  int
	BaseDelay time.Duration
	MaxDelay  time.Duration
}

// Validate reports configuration problems before any request is sent.
func (p RetryPolicy) Validate() error {
	if p.Attempts < 1 {
		return errors.New("attempts must be at least 1")
	}
	if p.BaseDelay <= 0 {
		return errors.New("base delay must be positive")
	}
	if p.MaxDelay < p.BaseDelay {
		return errors.New("max delay must be greater than or equal to base delay")
	}
	return nil
}

// Backoff returns the wait before attempt n+1. Delays double from BaseDelay
// and never exceed MaxDelay.
func (p RetryPolicy) Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	delay := p.BaseDelay
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= p.MaxDelay {
			return p.MaxDelay
		}
	}
	if delay > p.MaxDelay {
		return p.MaxDelay
	}
	return delay
}

// Result describes one URL after the retry loop finishes.
type Result struct {
	URL       string
	Status    int
	Attempts  int
	BodyBytes int64
	Err       string
}

// OK reports whether the last attempt produced a 2xx response without error.
func (r Result) OK() bool {
	return r.Err == "" && r.Status >= 200 && r.Status < 300
}

// RetryableStatus reports whether an HTTP status is worth another attempt.
func RetryableStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusInternalServerError,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// Fetcher performs GET requests under a RetryPolicy.
type Fetcher struct {
	Client *http.Client
	Policy RetryPolicy
	Sleep  func(time.Duration)
}

// NewFetcher builds a Fetcher with the given policy and a default client.
func NewFetcher(policy RetryPolicy) *Fetcher {
	return &Fetcher{
		Client: &http.Client{Timeout: 10 * time.Second},
		Policy: policy,
		Sleep:  time.Sleep,
	}
}

// Get fetches url, retrying transport errors and retryable statuses.
func (f *Fetcher) Get(ctx context.Context, url string) Result {
	res := Result{URL: url}
	for attempt := 1; attempt <= f.Policy.Attempts; attempt++ {
		res.Attempts = attempt
		res.Err = ""
		status, size, err := f.once(ctx, url)
		res.Status = status
		res.BodyBytes = size
		if err == nil && !RetryableStatus(status) {
			return res
		}
		if err != nil {
			res.Err = err.Error()
		} else {
			res.Err = fmt.Sprintf("retryable status %d", status)
		}
		if attempt == f.Policy.Attempts {
			break
		}
		f.Sleep(f.Policy.Backoff(attempt))
	}
	return res
}

func (f *Fetcher) once(ctx context.Context, url string) (int, int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("User-Agent", "retryget/0.1")
	resp, err := f.Client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	size, copyErr := io.Copy(io.Discard, resp.Body)
	if copyErr != nil {
		return resp.StatusCode, size, copyErr
	}
	return resp.StatusCode, size, nil
}
