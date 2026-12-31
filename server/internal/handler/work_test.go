package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"uniworker/internal/auth"
	"uniworker/internal/db"
)

func TestWorkPrivacyRelationsAndIndependentLifecycle(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	call := func(actor, method, path string, body any, code int) string {
		t.Helper()
		role := "user"
		if actor == "u-admin" {
			role = "admin"
		}
		token, err := auth.IssueToken(secret, auth.Principal{UserID: actor, Role: role}, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api/v1/work"+path, bytes.NewReader(raw))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s expected %d got %d %.180s", path, code, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	save := func(v db.Work) db.Work {
		t.Helper()
		raw := call("u-admin", "POST", "", map[string]any{"item": v, "action": "save"}, 200)
		var out []db.Work
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatal(err)
		}
		return out[0]
	}
	p := save(db.Work{Kind: "project", Private: true, Title: "scope-test"})
	a := save(db.Work{Kind: "issue", Title: "scope-issue", Project: p.ID})
	if len(a.Tasks) > 0 {
		t.Fatal("planning triggered a run")
	}
	if strings.Contains(call("u-songjia", "GET", "", nil, 200), "scope-") {
		t.Fatal("private content visible")
	}
	call("u-songjia", "GET", "/"+a.ID+"/history", nil, 404)
	p.Members = []string{"u-songjia"}
	p = save(p)
	call("u-songjia", "GET", "/"+a.ID+"/history", nil, 200)
	var file map[string]string
	raw := call("u-admin", "POST", "/"+a.ID+"/files", map[string]any{"name": "demo.txt", "content": []byte("test")}, 201)
	if json.Unmarshal([]byte(raw), &file) != nil || file["id"] == "" {
		t.Fatal("file not saved")
	}
	url := "/" + a.ID + "/files?file=" + file["id"]
	if !strings.Contains(call("u-songjia", "GET", url, nil, 200), "dGVzdA==") {
		t.Fatal("file corrupt")
	}
	call("u-songjia", "POST", "/"+a.ID+"/files", map[string]string{"remove": file["id"]}, 403)
	b := save(db.Work{Kind: "issue", Project: p.ID, Title: "B", Blocker: a.ID})
	a.Blocker = b.ID
	call("u-admin", "POST", "", map[string]any{"item": a, "action": "save"}, 409)
	a.Blocker = ""
	call("u-songjia", "POST", "", map[string]any{"item": a, "action": "comment", "text": "hello"}, 200)
	call("u-admin", "POST", "", map[string]any{"item": a, "action": "save"}, 409)
	call("u-admin", "POST", "", map[string]any{"item": b, "action": "start"}, 409)
	p.Members = nil
	save(p)
	call("u-songjia", "GET", "/"+a.ID+"/history", nil, 404)
	call("u-songjia", "GET", url, nil, 404)
	call("u-admin", "POST", "/"+a.ID+"/files", map[string]string{"remove": file["id"]}, 200)
	call("u-admin", "GET", url, nil, 404)
	list, err := store.WorkList(context.Background(), auth.Principal{UserID: "u-admin", Role: "admin"})
	if err != nil || len(list) != 3 {
		t.Fatal(err, len(list))
	}
}

func TestImportPlanRelationsAtomic(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	ctx := t.Context()
	token, _ := auth.IssueToken(secret, auth.Principal{UserID: "u-admin", Role: "admin"}, time.Hour)
	seed := []db.Work{{ID: "dst", Title: "dst", Kind: "project", Owner: "u-admin", Private: true}}
	if err := store.WorkSave(ctx, seed, "u-admin"); err != nil {
		t.Fatal(err)
	}
	send := func(items []db.Work, want int) {
		body, _ := json.Marshal(map[string]any{"action": "import", "item": seed[0], "items": items})
		r := httptest.NewRequest("POST", "/api/v1/work", bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	a, b := db.Work{ID: "a", Kind: "issue", Title: "parent", Owner: "untrusted", Tasks: []string{"old"}}, db.Work{ID: "b", Kind: "issue", Title: "child", Parent: "a"}
	a.Parent = "b"
	send([]db.Work{b, a}, 409)
	a.Parent = ""
	send([]db.Work{b, a}, 200)
	rows, err := store.WorkList(ctx, auth.Principal{UserID: "u-admin", Role: "admin"})
	if err != nil || len(rows) != 3 {
		t.Fatal("non-atomic import", err, len(rows))
	}
	var parent, ref string
	for _, v := range rows {
		if len(v.Tasks) > 0 || v.Owner != "u-admin" {
			t.Fatal("authority inherited")
		}
		if v.Title == "parent" {
			parent = v.ID
		}
		if v.Title == "child" {
			ref = v.Parent
		}
	}
	if parent == "" || ref != parent || parent == "a" {
		t.Fatal("reference not remapped")
	}
}
