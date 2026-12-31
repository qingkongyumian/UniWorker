package handler_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uniworker/internal/auth"
	"uniworker/internal/db"
	"uniworker/internal/scheduler"
)

func TestPlanIsolationAndDelivery(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	ctx := context.Background()
	if _, err := scheduler.Next("@every 5s", time.Now()); err == nil {
		t.Fatal("accepted subminute")
	}
	admin, _ := auth.IssueToken(secret, auth.Principal{UserID: "u-admin", Role: "admin"}, time.Hour)
	user, _ := auth.IssueToken(secret, auth.Principal{UserID: "u-songjia", Role: "user"}, time.Hour)
	call := func(tok, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s want %d got %d %.120s", path, want, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	base := "/api/v1/plans"
	raw := call(admin, "POST", base, `{"action":"create","plan":{"title":"owner-only","prompt":"example","hook":true,"filter":"release","employee":"se-001","selection":{"agent":"eino"}}}`, 200)
	var info map[string]string
	if json.Unmarshal([]byte(raw), &info) != nil || len(info["secret"]) != 72 {
		t.Fatal("missing credential")
	}
	if strings.Contains(call(user, "GET", base, "", 200), "owner-only") || strings.Contains(call(admin, "GET", base, "", 200), info["secret"]) {
		t.Fatal("list leaked data")
	}
	call(user, "POST", base, `{"action":"run","plan":{"id":"`+info["id"]+`"}}`, 404)
	hook := "/hooks/plans/" + info["id"]
	call(strings.Repeat("a", 72), "POST", hook, `{"id":"x"}`, 403)
	call(info["secret"], "POST", hook, `{"id":"x","event":"ignore"}`, 200)
	if err := store.SetUserStatus(ctx, "u-admin", "disabled"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		call(info["secret"], "POST", hook, `{"id":"x","event":"release"}`, 409)
	}
	runs, err := store.Deliveries(ctx, "u-admin")
	if err != nil || len(runs) != 1 || runs[0].Task != "" || runs[0].Outcome != "创建者不可用" {
		t.Fatal(err, runs)
	}
	v := db.Plan{ID: "once", Due: 123, Owner: "u-songjia"}
	if err = store.CreatePlan(ctx, v, ""); err != nil {
		t.Fatal(err)
	}
	if store.ClaimDelivery(ctx, v, "manual", 0) != nil || store.ClaimDelivery(ctx, v, "tick", 0) == nil {
		t.Fatal("one shot duplicated")
	}
}
