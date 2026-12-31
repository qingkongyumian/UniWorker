package db

import (
	"path/filepath"
	"testing"
)

func TestBackfillRBACIdempotent(t *testing.T) {
	st, err := Open("sqlite", filepath.Join(t.TempDir(), "rbac.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Seed(ctx, "../../../employees"); err != nil {
		t.Fatal(err)
	}
	if err := st.SeedFactories(ctx); err != nil {
		t.Fatal(err)
	}

	if err := st.BackfillRBAC(ctx); err != nil {
		t.Fatal(err)
	}
	roles, err := st.Roles(ctx)
	if err != nil || len(roles) != 3 {
		t.Fatalf("必须种出 3 个内置角色: %d %v", len(roles), err)
	}
	if roles[0].Code != "R-01" || !roles[0].Builtin || roles[0].DataScope != "all" {
		t.Fatalf("内置角色顺序或字段不对: %+v", roles[0])
	}
	if roles[0].Menus["audit"] != "edit" {
		t.Fatalf("管理员必须能编辑审计: %+v", roles[0].Menus)
	}

	grants, err := st.UserRoles(ctx, "u-songjia")
	if err != nil || len(grants) != 1 || grants[0].Code != "R-03" {
		t.Fatalf("user 必须映射到 R-03: %+v %v", grants, err)
	}
	if grants[0].Menus["approvals"] != "read" || grants[0].Menus["audit"] != "none" {
		t.Fatalf("R-03 预设不对: %+v", grants[0].Menus)
	}

	// 第二次运行不得改变任何东西
	var rolesBefore, grantsBefore int
	if err := st.queryRow(ctx, `SELECT COUNT(*) FROM roles`).Scan(&rolesBefore); err != nil {
		t.Fatal(err)
	}
	if err := st.queryRow(ctx, `SELECT COUNT(*) FROM user_roles`).Scan(&grantsBefore); err != nil {
		t.Fatal(err)
	}
	if err := st.BackfillRBAC(ctx); err != nil {
		t.Fatal(err)
	}
	var rolesAfter, grantsAfter int
	if err := st.queryRow(ctx, `SELECT COUNT(*) FROM roles`).Scan(&rolesAfter); err != nil {
		t.Fatal(err)
	}
	if err := st.queryRow(ctx, `SELECT COUNT(*) FROM user_roles`).Scan(&grantsAfter); err != nil {
		t.Fatal(err)
	}
	if rolesBefore != rolesAfter || grantsBefore != grantsAfter {
		t.Fatalf("回填必须幂等: roles %d→%d grants %d→%d", rolesBefore, rolesAfter, grantsBefore, grantsAfter)
	}

	// 内置角色不可原地修改
	if err := st.SaveRole(ctx, Role{ID: "R-01", Code: "R-01", Name: "改名"}); err == nil {
		t.Fatal("内置角色必须拒绝修改")
	}

	// 自定义角色：保存、授权、归档后不再生效
	custom := Role{ID: "role-own", Code: "OWN-01", Name: "仅本人", DataScope: "own", Menus: map[string]string{"tasks": "read"}, Projects: []string{}}
	if err := st.SaveRole(ctx, custom); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserRoles(ctx, "u-songjia", []string{"role-own"}, "u-admin"); err != nil {
		t.Fatal(err)
	}
	got, err := st.UserRoles(ctx, "u-songjia")
	if err != nil || len(got) != 1 || got[0].Code != "OWN-01" || got[0].DataScope != "own" {
		t.Fatalf("自定义角色授权失败: %+v %v", got, err)
	}
	if err := st.SetRoleArchived(ctx, "role-own", true); err != nil {
		t.Fatal(err)
	}
	if got, err = st.UserRoles(ctx, "u-songjia"); err != nil || len(got) != 0 {
		t.Fatalf("归档后的角色不应再生效: %+v %v", got, err)
	}
	if err := st.SetRoleArchived(ctx, "missing", true); err == nil {
		t.Fatal("归档不存在的角色必须报错")
	}
}

func TestTaskProjectBackfill(t *testing.T) {
	st, err := Open("sqlite", filepath.Join(t.TempDir(), "rbac-proj.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()

	if _, err := st.CreateTask(ctx, Task{ID: "TW-1", EmployeeID: "se-001", RequesterID: "u-1", Status: "todo", Title: "t", Prompt: "p"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.exec(ctx, `INSERT INTO work_items(id,kind,project_id,owner_id,version,modified,payload) VALUES('p-1','project','','u-1',1,'2026-01-01 00:00:00',?)`,
		`{"title":"项目","tasks":["TW-1"]}`); err != nil {
		t.Fatal(err)
	}

	if err := st.BackfillRBAC(ctx); err != nil {
		t.Fatal(err)
	}
	var projectID string
	if err := st.queryRow(ctx, `SELECT project_id FROM tasks WHERE id='TW-1'`).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	if projectID != "p-1" {
		t.Fatalf("任务必须回填所属项目: %q", projectID)
	}

	ids, err := st.TaskIDsInProjects(ctx, []string{"p-1"})
	if err != nil || !ids["TW-1"] {
		t.Fatalf("按项目取任务失败: %+v %v", ids, err)
	}
	if empty, err := st.TaskIDsInProjects(ctx, nil); err != nil || len(empty) != 0 {
		t.Fatalf("空项目列表必须返回空集合: %+v %v", empty, err)
	}

	if _, err := st.exec(ctx, `INSERT INTO users(id,username,display_name,role,dept,password_hash,status,created_at) VALUES('u-9','nine','九','user','架构组','x','active','2026-01-01 00:00:00')`); err != nil {
		t.Fatal(err)
	}
	inDept, err := st.UsersInDept(ctx, "架构组")
	if err != nil || !inDept["u-9"] {
		t.Fatalf("按部门取用户失败: %+v %v", inDept, err)
	}
	if none, err := st.UsersInDept(ctx, ""); err != nil || len(none) != 0 {
		t.Fatalf("空部门必须返回空集合: %+v %v", none, err)
	}
}
