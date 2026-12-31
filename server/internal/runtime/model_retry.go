package runtime

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

type retryTraceKey struct{}

// Only the inference request can be retried. Never restart the agent or its tools.
type modelTransport struct{ base http.RoundTripper }

func modelBackoff(resp *http.Response, attempt int) time.Duration {
	if attempt >= 2 || (resp.StatusCode != 429 && resp.StatusCode != 503) {
		return 0
	}
	delay := 250 * time.Millisecond << attempt
	if value := strings.TrimSpace(resp.Header.Get("Retry-After")); value != "" {
		if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
			delay = max(delay, time.Duration(seconds)*time.Second)
		} else if when, err := http.ParseTime(value); err == nil {
			delay = max(delay, time.Until(when))
		} else {
			return 0
		}
	}
	if delay > 5*time.Second {
		return 0
	}
	return delay
}
func (t modelTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	current := req
	for attempt := 0; ; attempt++ {
		resp, err := t.base.RoundTrip(current)
		if err != nil || req.Method != http.MethodPost || req.GetBody == nil || !strings.HasSuffix(req.URL.Path, "/chat/completions") {
			return resp, err
		}
		delay := modelBackoff(resp, attempt)
		if delay == 0 {
			return resp, nil
		}
		if until, ok := ctx.Deadline(); ok && time.Until(until) <= delay {
			return resp, nil
		}
		resp.Body.Close()
		if report, ok := ctx.Value(retryTraceKey{}).(func(int, int, time.Duration)); ok {
			report(attempt+1, resp.StatusCode, delay)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		current = req.Clone(ctx)
		current.Body, err = req.GetBody()
		if err != nil {
			return nil, err
		}
	}
}
