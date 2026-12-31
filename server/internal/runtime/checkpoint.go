package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/compose"

	"uniworker/internal/db"
)

// DBCheckPointStore implements Eino's adk.CheckPointStore & CheckPointDeleter
// backed by our durable eino_checkpoints SQL table (SQLite WAL or PostgreSQL 17).
type DBCheckPointStore struct {
	store *db.Store
	mu    sync.RWMutex
	mem   map[string][]byte // fast local cache synced with DB
}

var _ adk.CheckPointStore = (*DBCheckPointStore)(nil)
var _ adk.CheckPointDeleter = (*DBCheckPointStore)(nil)

func NewDBCheckPointStore(store *db.Store) *DBCheckPointStore {
	return &DBCheckPointStore{
		store: store,
		mem:   make(map[string][]byte),
	}
}

func (c *DBCheckPointStore) Get(ctx context.Context, checkPointID string) ([]byte, bool, error) {
	if c.store != nil {
		b, ok, err := c.store.GetCheckpoint(ctx, checkPointID)
		if err != nil {
			return nil, false, err
		}
		if ok {
			return b, true, nil
		}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	b, ok := c.mem[checkPointID]
	return b, ok, nil
}

func (c *DBCheckPointStore) Set(ctx context.Context, checkPointID string, checkPoint []byte) error {
	cp := make([]byte, len(checkPoint))
	copy(cp, checkPoint)
	c.mu.Lock()
	c.mem[checkPointID] = cp
	c.mu.Unlock()
	if c.store != nil {
		taskID, _ := ctx.Value(taskIDCtxKey{}).(string)
		return c.store.SetCheckpoint(ctx, checkPointID, taskID, "v1", cp)
	}
	return nil
}

func (c *DBCheckPointStore) Delete(ctx context.Context, checkPointID string) error {
	c.mu.Lock()
	delete(c.mem, checkPointID)
	c.mu.Unlock()
	if c.store != nil {
		return c.store.DeleteCheckpoint(ctx, checkPointID)
	}
	return nil
}

type taskIDCtxKey struct{}

func WithTaskID(ctx context.Context, taskID string) context.Context {
	return context.WithValue(ctx, taskIDCtxKey{}, taskID)
}

// VersionedJSONSerializer implements compose.Serializer with an explicit schema_version
// envelope for forward-compatible graph state persistence (avoiding opaque gob breakage).
type VersionedJSONSerializer struct {
	Version string
}

var _ compose.Serializer = (*VersionedJSONSerializer)(nil)

type envelope struct {
	SchemaVersion string          `json:"schema_version"`
	Data          json.RawMessage `json:"data"`
}

func (s *VersionedJSONSerializer) Marshal(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	ver := s.Version
	if ver == "" {
		ver = "v1"
	}
	return json.Marshal(envelope{SchemaVersion: ver, Data: raw})
}

func (s *VersionedJSONSerializer) Unmarshal(data []byte, v any) error {
	var env envelope
	if err := json.Unmarshal(data, &env); err == nil && env.SchemaVersion != "" && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, v)
	}
	return fmt.Errorf("checkpoint payload missing schema_version envelope")
}
