package handler_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"uniworker/internal/auth"
	"uniworker/internal/db"
)

func TestRBACEnforcement(t *testing.T) {
	srv, store, secret := newStrictTestServer(t)
	router := srv.Router()
	ctx := t.Context()
	if err := store.BackfillRBAC(ctx); err != nil {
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

	call := func(tok, method, path, body string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Factory-ID", "hz-01")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	// 排除 capability 的干扰：先给成员 api:run 授权
	if code, body := call(admin, "PUT", "/resources", `{"key":"api:run","ids":["u-songjia"]}`); code != 200 {
		t.Fatalf("授权 api:run 失败: %d %s", code, body)
	}

	// 1) 默认关闭：行为与现在完全一致
	if _, me := call(user, "GET", "/auth/me", ""); strings.Contains(me, "menus") {
		t.Fatalf("未开启时不应返回 menus: %s", me)
	}
	if code, _ := call(user, "POST", "/tasks", `{"employeeId":"se-001","title":"t","prompt":"p"}`); code == 403 {
		t.Fatal("未开启时不应被菜单层拦截")
	}

	// 2) 开启后：R-03 预设下工作流仍可写，/auth/me 带上菜单与数据范围
	t.Setenv("UNIWORKER_RBAC_ENFORCE", "1")
	_, me := call(user, "GET", "/auth/me", "")
	if !strings.Contains(me, `"menus"`) || !strings.Contains(me, `"approvals":"read"`) || !strings.Contains(me, `"audit":"none"`) {
		t.Fatalf("开启后必须返回菜单权限: %s", me)
	}
	if !strings.Contains(me, `"scope"`) {
		t.Fatalf("开启后必须返回数据范围: %s", me)
	}
	if code, _ := call(user, "POST", "/tasks", `{"employeeId":"se-001","title":"t","prompt":"p"}`); code == 403 {
		t.Fatal("R-03 对工作流有编辑权限，不应被拦截")
	}

	// 3) 自定义只读角色：写被拦、读放行
	if err := store.SaveRole(ctx, db.Role{ID: "role-ro", Code: "RO-01", Name: "只读", DataScope: "all", Menus: map[string]string{"tasks": "read"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetUserRoles(ctx, "u-songjia", []string{"role-ro"}, "u-admin"); err != nil {
		t.Fatal(err)
	}
	if code, body := call(user, "POST", "/tasks", `{"employeeId":"se-001","title":"t","prompt":"p"}`); code != 403 {
		t.Fatalf("只读角色写任务必须 403，实际 %d: %s", code, body)
	}
	if code, _ := call(user, "GET", "/tasks", ""); code != 200 {
		t.Fatalf("只读角色读任务必须放行，实际 %d", code)
	}

	// 4) 数据范围：own 只看自己的，all 能放宽到别人的
	if _, err := store.CreateTask(ctx, db.Task{ID: "TW-A", EmployeeID: "se-001", RequesterID: "u-songjia", Status: "done", Title: "我的", Prompt: "p"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateTask(ctx, db.Task{ID: "TW-B", EmployeeID: "se-001", RequesterID: "u-admin", Status: "done", Title: "别人的", Prompt: "p"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRole(ctx, db.Role{ID: "role-own", Code: "OWN-01", Name: "仅本人", DataScope: "own", Menus: map[string]string{"tasks": "edit"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetUserRoles(ctx, "u-songjia", []string{"role-own"}, "u-admin"); err != nil {
		t.Fatal(err)
	}
	if _, list := call(user, "GET", "/tasks", ""); strings.Contains(list, "TW-B") || !strings.Contains(list, "TW-A") {
		t.Fatalf("scope=own 必须只看到自己的任务: %s", list)
	}
	if err := store.SaveRole(ctx, db.Role{ID: "role-all", Code: "ALL-01", Name: "全部", DataScope: "all", Menus: map[string]string{"tasks": "edit"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetUserRoles(ctx, "u-songjia", []string{"role-all"}, "u-admin"); err != nil {
		t.Fatal(err)
	}
	if _, list := call(user, "GET", "/tasks", ""); !strings.Contains(list, "TW-A") || !strings.Contains(list, "TW-B") {
		t.Fatalf("scope=all 必须放宽到全部任务: %s", list)
	}
	// 列表放宽后详情也必须可读，否则会出现「看得到点不开」
	if code, body := call(user, "GET", "/tasks/TW-B", ""); code != 200 {
		t.Fatalf("scope=all 时任务详情必须可读: %d %s", code, body)
	}

	// 5) 管理员短路，不受角色层影响
	if code, _ := call(admin, "POST", "/tasks", `{"employeeId":"se-001","title":"t","prompt":"p"}`); code == 403 {
		t.Fatal("管理员必须短路放行")
	}
}
