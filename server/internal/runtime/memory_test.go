package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"uniworker/internal/config"
	"uniworker/internal/db"
)

func writeMemory(t *testing.T, dir, id, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, id), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id, "memory.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMemoryPrompt(t *testing.T) {
	dir := t.TempDir()
	body := "# 记忆\n\n## 长期约定\n- 销售额口径排除内部测试单\n"
	writeMemory(t, dir, "se-001", body)

	if got := loadMemoryPrompt(dir, "se-001"); got != strings.TrimSpace(body) {
		t.Fatalf("memory not loaded: %q", got)
	}
	if got := loadMemoryPrompt(dir, "se-002"); got != "" {
		t.Fatalf("employee without memory.md must yield empty string, got %q", got)
	}
	if got := loadMemoryPrompt("", "se-001"); got != "" {
		t.Fatalf("empty employees dir must yield empty string, got %q", got)
	}
	if got := loadMemoryPrompt(dir, "../se-001"); got != "" {
		t.Fatalf("path traversal must be rejected, got %q", got)
	}

	writeMemory(t, dir, "se-001", strings.Repeat("记", memoryCap+500))
	got := loadMemoryPrompt(dir, "se-001")
	if len(got) > memoryCap+len("\n...[truncated]") {
		t.Fatalf("memory not capped: %d bytes", len(got))
	}
	if !strings.HasSuffix(got, "[truncated]") {
		t.Fatal("capped memory must say it was truncated")
	}
}

func TestEmployeeInstructionIncludesMemory(t *testing.T) {
	dir := t.TempDir()
	writeMemory(t, dir, "se-001", "- 销售额口径排除内部测试单")

	eng := &Engine{Cfg: &config.Config{EmployeesDir: dir}}
	emp := &db.Employee{ID: "se-001", Badge: "SE-001", Name: "SQL 工程师", Duty: "写 SQL"}

	got, err := eng.employeeInstruction(context.Background(), emp, Selection{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "员工记忆") || !strings.Contains(got, "销售额口径排除内部测试单") {
		t.Fatalf("instruction must carry the employee memory: %s", got)
	}

	// An employee without memory.md keeps the previous instruction shape.
	other := &db.Employee{ID: "se-002", Badge: "SE-002", Name: "智能配置师", Duty: "配置"}
	got, err = eng.employeeInstruction(context.Background(), other, Selection{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "员工记忆") {
		t.Fatalf("instruction must not mention memory when there is none: %s", got)
	}
}
