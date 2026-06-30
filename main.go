package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type options struct {
	attempts  int
	baseDelay time.Duration
	maxDelay  time.Duration
	timeout   time.Duration
	jsonOut   bool
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("retryget", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var opts options
	fs.IntVar(&opts.attempts, "attempts", 4, "maximum attempts per URL")
	fs.DurationVar(&opts.baseDelay, "base-delay", 200*time.Millisecond, "wait before the first retry")
	fs.DurationVar(&opts.maxDelay, "max-delay", 5*time.Second, "upper bound for any single wait")
	fs.DurationVar(&opts.timeout, "timeout", 10*time.Second, "per-request timeout")
	fs.BoolVar(&opts.jsonOut, "json", false, "emit one JSON object per URL")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: retryget [flags] urls.txt")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	urls, err := readURLs(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "retryget: %v\n", err)
		return 1
	}
	policy := RetryPolicy{Attempts: opts.attempts, BaseDelay: opts.baseDelay, MaxDelay: opts.maxDelay}
	if err := policy.Validate(); err != nil {
		fmt.Fprintf(stderr, "retryget: %v\n", err)
		return 2
	}
	fetcher := NewFetcher(policy)
	fetcher.Client.Timeout = opts.timeout
	ctx := context.Background()
	failures := 0
	for _, url := range urls {
		res := fetcher.Get(ctx, url)
		if !res.OK() {
			failures++
		}
		if opts.jsonOut {
			writeJSON(stdout, res)
			continue
		}
		writeLine(stdout, res)
	}
	if failures > 0 {
		fmt.Fprintf(stderr, "%d of %d URLs failed\n", failures, len(urls))
		return 1
	}
	return 0
}

func writeLine(w io.Writer, res Result) {
	state := "ok"
	if !res.OK() {
		state = "fail"
	}
	fmt.Fprintf(w, "%-4s %-60s status=%d attempts=%d bytes=%d", state, res.URL, res.Status, res.Attempts, res.BodyBytes)
	if res.Err != "" {
		fmt.Fprintf(w, " error=%q", res.Err)
	}
	fmt.Fprintln(w)
}

func writeJSON(w io.Writer, res Result) {
	payload := struct {
		URL       string `json:"url"`
		Status    int    `json:"status"`
		Attempts  int    `json:"attempts"`
		BodyBytes int64  `json:"bytes"`
		Error     string `json:"error,omitempty"`
	}{res.URL, res.Status, res.Attempts, res.BodyBytes, res.Err}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func readURLs(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var urls []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		urls = append(urls, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(urls) == 0 {
		return nil, fmt.Errorf("no URLs found in %s", path)
	}
	return urls, nil
}
