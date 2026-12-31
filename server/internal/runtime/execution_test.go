package runtime_test

import (
	"context"
	"strings"
	"testing"

	"uniworker/internal/auth"
	"uniworker/internal/db"
)

func TestSetExecutionSwitchesEmployeeAndAgent(t *testing.T) {
	_, store, eng := setupTestEnv(t)
	ctx := context.Background()
	admin := auth.Principal{UserID: "u-admin", Username: "admin", DisplayName: "林工", Role: "admin", Dept: "架构组", Status: "active"}

	task, err := store.CreateTask(ctx, db.Task{
		EmployeeID:  "se-001",
		Title:       "切换执行方测试",
		Prompt:      "写一条 SQL",
		Status:      "todo",
		RequesterID: admin.UserID,
		Requester:   admin.DisplayName,
	})
	if err != nil {
		t.Fatal(err)
	}

	// switch the employee; the selection is validated and persisted
	switched, err := eng.SetExecution(ctx, task.ID, "se-002", "", admin)
	if err != nil {
		t.Fatalf("SetExecution failed: %v", err)
	}
	if switched.EmployeeID != "se-002" {
		t.Fatalf("employee not switched: %s", switched.EmployeeID)
	}
	raw, err := store.Selection(ctx, task.ID)
	if err != nil || !strings.Contains(raw, "eino") {
		t.Fatalf("selection not persisted: %q %v", raw, err)
	}

	// switch only the agent
	if _, err = eng.SetExecution(ctx, task.ID, "", "eino", admin); err != nil {
		t.Fatalf("agent switch failed: %v", err)
	}

	// a running task must refuse the switch
	if err = store.UpdateTaskStatus(ctx, task.ID, "in_progress", "", 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = eng.SetExecution(ctx, task.ID, "se-003", "", admin); err == nil {
		t.Fatal("running task must not be switchable")
	}

	// only the requester or an admin may switch
	if err = store.UpdateTaskStatus(ctx, task.ID, "todo", "", 0, 0); err != nil {
		t.Fatal(err)
	}
	other := auth.Principal{UserID: "u-songjia", Username: "songjia", DisplayName: "宋佳", Role: "user", Dept: "销售部", Status: "active"}
	if _, err = eng.SetExecution(ctx, task.ID, "se-003", "", other); err == nil {
		t.Fatal("a non-requester must not switch the execution side")
	}
}
