package runtime

import (
	"context"
	"github.com/cloudwego/eino/schema"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uniworker/internal/config"
	"uniworker/internal/db"
)

func TestModelRetry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		code    int
		after   string
		want    int
		success bool
	}{
		{"rate", 429, "0", 3, true}, {"down", 503, "", 3, false}, {"long", 429, "120", 1, false}, {"bad", 400, "", 1, false}, {"unknown", 504, "", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var count, events atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(b), "probe") {
					t.Error("lost body")
				}
				n := count.Add(1)
				w.Header().Set("Content-Type", "application/json")
				if tc.success && n == 3 {
					io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
					return
				}
				w.Header().Set("Retry-After", tc.after)
				w.WriteHeader(tc.code)
				io.WriteString(w, `{"error":{"message":"temporary"}}`)
			}))
			defer srv.Close()
			ctx := context.WithValue(t.Context(), retryTraceKey{}, func(n, status int, d time.Duration) { events.Add(1) })
			m, _, err := BuildChatModel(ctx, &config.Config{LLMAPIKey: "fixture", LLMBaseURL: srv.URL + "/v1"}, &db.Employee{Model: "fixture"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			msg, err := m.Generate(ctx, []*schema.Message{schema.UserMessage("probe")})
			if tc.success != (err == nil) || tc.success && msg.Content != "ok" || int(count.Load()) != tc.want || events.Load() != count.Load()-1 {
				t.Fatalf("calls=%d events=%d err=%v", count.Load(), events.Load(), err)
			}
		})
	}
}
func TestModelRetryCancel(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(503) }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx = context.WithValue(ctx, retryTraceKey{}, func(int, int, time.Duration) { cancel() })
	req, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+"/chat/completions", strings.NewReader("probe"))
	_, err := (modelTransport{base: http.DefaultTransport}).RoundTrip(req)
	if err != context.Canceled || calls.Load() != 1 {
		t.Fatalf("calls=%d err=%v", calls.Load(), err)
	}
}
