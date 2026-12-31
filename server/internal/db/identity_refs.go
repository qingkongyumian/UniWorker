package db

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"uniworker/internal/uwrn"
)

// IdentityRefsEnabled is the switch for storing references as uid. It stays off by default:
// turning it on rewrites references, so it must be an explicit deployment decision.
func IdentityRefsEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("UNIWORKER_IDENTITY_REFS"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// selectionDoc mirrors runtime.Selection's JSON plus a name snapshot. db cannot import runtime
// (that would be a cycle), so the shape is duplicated here on purpose.
type selectionDoc struct {
	Model  string            `json:"model,omitempty"`
	Agent  string            `json:"agent"`
	Host   string            `json:"host"`
	Skills []string          `json:"skills"`
	Tools  []string          `json:"tools"`
	Names  map[string]string `json:"names,omitempty"`
}

// selectionToUIDs rewrites the addressable parts of a stored selection to uid and records the
// handle each uid had at write time. Tools stay as they are: they are composite grant keys
// (host__mcp__tool), not a single resource id.
func (s *Store) selectionToUIDs(ctx context.Context, raw string) string {
	var doc selectionDoc
	if json.Unmarshal([]byte(raw), &doc) != nil {
		return raw
	}
	if doc.Names == nil {
		doc.Names = map[string]string{}
	}
	converted := false
	conv := func(t uwrn.Type, v string) string {
		if v == "" || uwrn.ValidUID(v) {
			return v
		}
		ident, err := s.IdentityOf(ctx, t, v)
		if err != nil {
			return v
		}
		converted = true
		doc.Names[ident.UID] = ident.Handle
		return ident.UID
	}
	doc.Agent = conv(uwrn.Agent, doc.Agent)
	doc.Host = conv(uwrn.Host, doc.Host)
	for i, sk := range doc.Skills {
		doc.Skills[i] = conv(uwrn.Skill, sk)
	}
	if !converted && len(doc.Names) == 0 {
		doc.Names = nil // 已经是 uid 形态：原样返回，重复转换保持幂等
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return raw
	}
	return string(out)
}

// selectionFromUIDs resolves uid references back to legacy ids so every existing consumer keeps
// working. Values that are not uids pass through, which makes the read tolerant of mixed data.
func (s *Store) selectionFromUIDs(ctx context.Context, raw string) string {
	var doc selectionDoc
	if json.Unmarshal([]byte(raw), &doc) != nil {
		return raw
	}
	back := func(v string) string {
		if !uwrn.ValidUID(v) {
			return v
		}
		if ident, err := s.IdentityByUID(ctx, v); err == nil {
			return ident.ID
		}
		return v
	}
	doc.Agent = back(doc.Agent)
	doc.Host = back(doc.Host)
	for i, sk := range doc.Skills {
		doc.Skills[i] = back(sk)
	}
	doc.Names = nil
	out, err := json.Marshal(doc)
	if err != nil {
		return raw
	}
	return string(out)
}

// ExpandGrantKeys makes a grants map readable through both the legacy id and the uid of the
// resource a key points at, so a reference can be migrated one side at a time.
func (s *Store) ExpandGrantKeys(ctx context.Context, g map[string][]string) map[string][]string {
	out := map[string][]string{}
	for k, v := range g {
		out[k] = v
	}
	for k, ids := range g {
		kind, id, ok := strings.Cut(k, ":")
		if !ok {
			continue
		}
		t := uwrn.Type(kind)
		if _, known := uwrn.Specs[t]; !known {
			continue
		}
		var ident *Identity
		if uwrn.ValidUID(id) {
			ident, _ = s.IdentityByUID(ctx, id)
		} else {
			ident, _ = s.IdentityOf(ctx, t, id)
		}
		if ident == nil {
			continue
		}
		out[kind+":"+ident.UID] = ids
		out[kind+":"+ident.ID] = ids
	}
	return out
}

// RewriteGrantsToUIDs stores every resolvable grant key in its uid form. It is idempotent and
// only called when the switch is on.
func (s *Store) RewriteGrantsToUIDs(ctx context.Context) error {
	raw, err := s.SelectionGrants(ctx)
	if err != nil || raw == "" {
		return err
	}
	g := map[string][]string{}
	if json.Unmarshal([]byte(raw), &g) != nil {
		return nil
	}
	out := map[string][]string{}
	for k, ids := range g {
		kind, id, ok := strings.Cut(k, ":")
		if !ok {
			out[k] = ids
			continue
		}
		t := uwrn.Type(kind)
		if _, known := uwrn.Specs[t]; !known || uwrn.ValidUID(id) {
			out[k] = ids
			continue
		}
		ident, err := s.IdentityOf(ctx, t, id)
		if err != nil {
			out[k] = ids
			continue
		}
		out[kind+":"+ident.UID] = ids
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return err
	}
	_, err = s.exec(ctx, `INSERT INTO app_settings(k,v) VALUES('resource_grants',?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, string(encoded))
	return err
}
