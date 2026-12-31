package runtime

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components"

	"uniworker/internal/db"
	"uniworker/internal/guard"
)

// SSEEvent represents a normalized real-time event pushed to web clients.
type SSEEvent struct {
	Type   string `json:"type"`
	TaskID string `json:"taskId"`
	Data   any    `json:"data"`
}

// EventBus is a lightweight in-process fan-out hub for Task SSE streams.
type EventBus struct {
	mu   sync.RWMutex
	subs map[string]map[chan SSEEvent]struct{}
}

func NewEventBus() *EventBus {
	return &EventBus{subs: make(map[string]map[chan SSEEvent]struct{})}
}

func (b *EventBus) Subscribe(taskID string) (chan SSEEvent, func()) {
	ch := make(chan SSEEvent, 32)
	b.mu.Lock()
	if b.subs[taskID] == nil {
		b.subs[taskID] = make(map[chan SSEEvent]struct{})
	}
	b.subs[taskID][ch] = struct{}{}
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		delete(b.subs[taskID], ch)
		close(ch)
		b.mu.Unlock()
	}
}

func (b *EventBus) Publish(ev SSEEvent) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for ch := range b.subs[ev.TaskID] {
		select {
		case ch <- ev:
		default:
		}
	}
	// Also broadcast to wildcard "*" listeners (board-level live refresh)
	for ch := range b.subs["*"] {
		select {
		case ch <- ev:
		default:
		}
	}
}

// TraceCallback builds an Eino callbacks.Handler that redacts payloads,
// records step timings/tokens into trace_events, and streams live SSE updates.
type TraceCallback struct {
	store    *db.Store
	bus      *EventBus
	redactor *guard.Redactor
	taskID   string
	runID    string
	mu       sync.Mutex
	starts   map[string]time.Time
	tokens   int64
}

func NewTraceCallback(store *db.Store, bus *EventBus, redactor *guard.Redactor, taskID, runID string) *TraceCallback {
	return &TraceCallback{
		store:    store,
		bus:      bus,
		redactor: redactor,
		taskID:   taskID,
		runID:    runID,
		starts:   make(map[string]time.Time),
	}
}

func (t *TraceCallback) TotalTokens() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.tokens
}

func (t *TraceCallback) Handler() callbacks.Handler {
	return callbacks.NewHandlerBuilder().
		OnStartFn(func(ctx context.Context, info *callbacks.RunInfo, input callbacks.CallbackInput) context.Context {
			if info == nil || info.Component != components.ComponentOfTool {
				return ctx
			}
			t.mu.Lock()
			t.starts[info.Name] = time.Now()
			t.mu.Unlock()
			return ctx
		}).
		OnEndFn(func(ctx context.Context, info *callbacks.RunInfo, output callbacks.CallbackOutput) context.Context {
			if info == nil || info.Component != components.ComponentOfTool {
				return ctx
			}
			t.mu.Lock()
			started := t.starts[info.Name]
			delete(t.starts, info.Name)
			t.mu.Unlock()
			lat := time.Since(started).Milliseconds()
			if started.IsZero() || lat < 0 {
				lat = 0
			}
			raw, _ := json.Marshal(output)
			red := t.redactor.Redact(string(raw))
			if red.TotalHits > 0 && t.store != nil {
				t.store.IncRedactionHits(ctx, red.RuleCounts)
			}
			ioPreview := red.Text
			if len(ioPreview) > 600 {
				ioPreview = ioPreview[:600] + "..."
			}
			ev := db.TraceEvent{
				RunID:     t.runID,
				TaskID:    t.taskID,
				Name:      "Tool · " + info.Name,
				Kind:      "tool",
				LatencyMs: lat,
				Tokens:    0,
				Detail:    "Eino Callback 捕获工具调用（出参已脱敏）",
				IO:        ioPreview,
			}
			if t.store != nil {
				_ = t.store.AppendTraceEvent(ctx, ev)
			}
			if t.bus != nil {
				t.bus.Publish(SSEEvent{Type: "tool.called", TaskID: t.taskID, Data: ev})
			}
			return ctx
		}).
		Build()
}
