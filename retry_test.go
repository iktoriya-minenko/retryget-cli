package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func testPolicy(attempts int) RetryPolicy {
	return RetryPolicy{Attempts: attempts, BaseDelay: 10 * time.Millisecond, MaxDelay: 40 * time.Millisecond}
}

func TestBackoffDoublesAndCaps(t *testing.T) {
	p := RetryPolicy{Attempts: 5, BaseDelay: 100 * time.Millisecond, MaxDelay: 350 * time.Millisecond}
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{1, 100 * time.Millisecond},
		{2, 200 * time.Millisecond},
		{3, 350 * time.Millisecond},
		{6, 350 * time.Millisecond},
	}
	for _, tc := range cases {
		if got := p.Backoff(tc.attempt); got != tc.want {
			t.Fatalf("Backoff(%d) = %v, want %v", tc.attempt, got, tc.want)
		}
	}
}

func TestGetRetriesThenSucceeds(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) < 3 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("payload"))
	}))
	defer server.Close()
	f := NewFetcher(testPolicy(4))
	var waits []time.Duration
	f.Sleep = func(d time.Duration) { waits = append(waits, d) }
	res := f.Get(context.Background(), server.URL)
	if !res.OK() {
		t.Fatalf("expected success, got %+v", res)
	}
	if res.Attempts != 3 {
		t.Fatalf("attempts = %d, want 3", res.Attempts)
	}
	if len(waits) != 2 {
		t.Fatalf("waits = %d, want 2", len(waits))
	}
	if res.BodyBytes != int64(len("payload")) {
		t.Fatalf("bytes = %d, want 7", res.BodyBytes)
	}
}

func TestGetStopsOnClientError(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		http.Error(w, "missing", http.StatusNotFound)
	}))
	defer server.Close()
	f := NewFetcher(testPolicy(3))
	f.Sleep = func(time.Duration) {}
	res := f.Get(context.Background(), server.URL)
	if res.OK() {
		t.Fatal("404 should not count as success")
	}
	if res.Attempts != 1 || atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("attempts = %d, calls = %d, want 1 and 1", res.Attempts, calls)
	}
}

func TestGetGivesUpAfterLastAttempt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "busy", http.StatusTooManyRequests)
	}))
	defer server.Close()
	f := NewFetcher(testPolicy(3))
	f.Sleep = func(time.Duration) {}
	res := f.Get(context.Background(), server.URL)
	if res.Attempts != 3 {
		t.Fatalf("attempts = %d, want 3", res.Attempts)
	}
	if res.Err == "" {
		t.Fatal("expected an error message after exhausting attempts")
	}
}

func TestPolicyValidate(t *testing.T) {
	if err := (RetryPolicy{Attempts: 0, BaseDelay: time.Second, MaxDelay: time.Second}).Validate(); err == nil {
		t.Fatal("expected error for zero attempts")
	}
	if err := (RetryPolicy{Attempts: 2, BaseDelay: time.Second, MaxDelay: time.Millisecond}).Validate(); err == nil {
		t.Fatal("expected error when max delay is below base delay")
	}
	if err := (RetryPolicy{Attempts: 2, BaseDelay: time.Second, MaxDelay: 2 * time.Second}).Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
