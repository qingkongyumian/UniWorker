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

	writeMemory(t, dir, "se-001", strings.Repeat("记", MemoryCap+500))
	got := loadMemoryPrompt(dir, "se-001")
	if len(got) > MemoryCap+len("\n...[truncated]") {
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

func TestMemoryPathRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"", ".", "..", "../se-001", "a/b", `a\b`, " se-001/../x "} {
		if _, ok := MemoryPath(dir, id); ok {
			t.Fatalf("id %q must be rejected", id)
		}
	}
	if _, ok := MemoryPath("", "se-001"); ok {
		t.Fatal("empty employees dir must be rejected")
	}
	if p, ok := MemoryPath(dir, "se-001"); !ok || p != filepath.Join(dir, "se-001", "memory.md") {
		t.Fatalf("valid id must resolve inside the dir, got %q %v", p, ok)
	}
}

func TestReadWriteMemory(t *testing.T) {
	dir := t.TempDir()
	if body, err := ReadMemory(dir, "se-001"); err != nil || body != "" {
		t.Fatalf("missing memory must read as empty: %q %v", body, err)
	}

	const first = "- 口径排除测试单"
	n, err := WriteMemory(dir, "se-001", first)
	if err != nil || n != len(first) {
		t.Fatalf("write failed: %d %v", n, err)
	}
	if body, err := ReadMemory(dir, "se-001"); err != nil || body != first {
		t.Fatalf("read after write mismatch: %q %v", body, err)
	}

	if _, err = WriteMemory(dir, "se-001", "新内容"); err != nil {
		t.Fatal(err)
	}
	if body, _ := ReadMemory(dir, "se-001"); body != "新内容" {
		t.Fatalf("overwrite failed: %q", body)
	}

	if _, err = WriteMemory(dir, "se-001", strings.Repeat("记", MemoryCap+1)); err == nil {
		t.Fatal("oversized memory must be rejected")
	}
	if _, err = WriteMemory(dir, "se-001", "bad\x00byte"); err == nil {
		t.Fatal("NUL byte must be rejected")
	}
	if _, err = WriteMemory(dir, "se-001", string([]byte{0xff, 0xfe})); err == nil {
		t.Fatal("invalid UTF-8 must be rejected")
	}
	if body, _ := ReadMemory(dir, "se-001"); body != "新内容" {
		t.Fatalf("rejected write must not clobber existing memory: %q", body)
	}
}
