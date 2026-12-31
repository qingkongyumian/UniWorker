package handler_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"uniworker/internal/auth"
)

func TestRolesAPI(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	if err := store.BackfillRBAC(t.Context()); err != nil {
		t.Fatal(err)
	}

	token := func(id, role string) string {
		tok, err := auth.IssueToken(secret, auth.Principal{UserID: id, Role: role}, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	admin, user := token("u-admin", "admin"), token("u-songjia", "user")

	call := func(tok, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Factory-ID", "hz-01")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s expected %d got %d: %s", method, path, want, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	menus := call(admin, "GET", "/rbac/menus", "", 200)
	if !strings.Contains(menus, `"key":"inbox"`) || !strings.Contains(menus, "不可见") || !strings.Contains(menus, "指定项目") {
		t.Fatalf("菜单定义必须来自服务端真源: %s", menus)
	}

	roles := call(admin, "GET", "/roles", "", 200)
	if !strings.Contains(roles, "R-01") || !strings.Contains(roles, "R-03") {
		t.Fatalf("必须列出内置角色: %s", roles)
	}

	// 内置角色不可原地修改
	call(admin, "POST", "/roles", `{"id":"R-01","code":"R-01","name":"改名","dataScope":"all","menus":{}}`, 400)

	// 自定义角色
	call(admin, "POST", "/roles", `{"id":"role-x","code":"X-01","name":"只读审计","dataScope":"own","menus":{"audit":"read"},"projects":[]}`, 200)
	call(admin, "POST", "/roles", `{"id":"role-y","code":"Y-01","name":"坏范围","dataScope":"nope","menus":{}}`, 400)
	call(admin, "POST", "/roles", `{"id":"role-z","code":"Z-01","name":"坏菜单","dataScope":"all","menus":{"audit":"write"}}`, 400)
	call(admin, "POST", "/roles", `{"id":"role-w","code":"W-01","name":"空项目","dataScope":"projects","menus":{},"projects":[]}`, 400)
	call(user, "POST", "/roles", `{"id":"role-u","code":"U-01","name":"越权","dataScope":"all","menus":{}}`, 403)

	// 成员授权
	call(admin, "PUT", "/users/u-songjia/roles", `{"roleIds":["role-x"]}`, 200)
	if body := call(admin, "GET", "/users/u-songjia/roles", "", 200); !strings.Contains(body, "role-x") {
		t.Fatalf("成员角色必须可读: %s", body)
	}
	call(user, "PUT", "/users/u-songjia/roles", `{"roleIds":[]}`, 403)

	// 归档 / 恢复
	call(admin, "POST", "/roles/role-x/archive", "", 200)
	call(admin, "POST", "/roles/role-x/restore", "", 200)
	call(admin, "POST", "/roles/missing/archive", "", 404)
}
