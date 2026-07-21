# retryget-cli

I built this while learning how Go's HTTP client behaves when a server is
briefly unhealthy. `retryget` reads a file of URLs, sends one GET per line,
and retries the ones that fail with a capped exponential backoff.

## What it does

- reads one URL per line and skips blank lines and `#` comments
- retries transport errors and the statuses 429, 500, 502, 503, 504
- waits base-delay, then doubles, but never longer than max-delay
- gives up on the first non-retryable status, so a 404 costs one attempt
- exits 1 when at least one URL is still failing after the final attempt

## Usage

    go install github.com/iktoriya-minenko/retryget-cli@latest
    retryget urls.txt --attempts 4 --base-delay 200ms --max-delay 5s

An input file can look like this:

    # staging webhooks
    https://hooks.staging.internal/orders
    https://hooks.staging.internal/payments

Sample output:

    ok   https://hooks.staging.internal/orders status=200 attempts=1 bytes=42
    fail https://hooks.staging.internal/payments status=503 attempts=4 bytes=0 error="retryable status 503"

Add `--json` to get one JSON object per URL instead, which is handy when the
output goes into a log pipeline.

## Things I hit while testing

- a retry only makes sense for 429 and 5xx; retrying a 404 just wastes time
- the cap matters: without max-delay, attempt 8 already waits minutes
- sleeping between attempts is injectable, so the tests run instantly

## Tests

    go test ./...
