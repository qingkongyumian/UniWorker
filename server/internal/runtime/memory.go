package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// MemoryCap bounds how much of an employee's memory.md reaches the model and the memory API.
// Writes are rejected above it so nothing is stored that the model would never see.
const MemoryCap = 8000

// MemoryPath resolves <employeesDir>/<id>/memory.md and rejects ids that could escape the directory.
func MemoryPath(employeesDir, id string) (string, bool) {
	if employeesDir == "" {
		return "", false
	}
	name := strings.TrimSpace(id)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		return "", false
	}
	base := filepath.Clean(employeesDir)
	full := filepath.Join(base, name, "memory.md")
	// 兜底：解析后的路径必须仍在员工目录内，即使将来放宽了上面的字符校验
	if !strings.HasPrefix(full, base+string(filepath.Separator)) {
		return "", false
	}
	return full, true
}

// ReadMemory returns the employee's memory.md as stored on disk; a missing file reads as empty.
func ReadMemory(employeesDir, id string) (string, error) {
	path, ok := MemoryPath(employeesDir, id)
	if !ok {
		return "", errors.New("无效的员工标识")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(raw), nil
}

// WriteMemory replaces memory.md atomically and returns the number of bytes written.
func WriteMemory(employeesDir, id, body string) (int, error) {
	path, ok := MemoryPath(employeesDir, id)
	if !ok {
		return 0, errors.New("无效的员工标识")
	}
	if !utf8.ValidString(body) || strings.ContainsRune(body, 0) {
		return 0, errors.New("记忆内容必须是 UTF-8 文本")
	}
	if len(body) > MemoryCap {
		return 0, fmt.Errorf("记忆内容不能超过 %d 字节", MemoryCap)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	tmp, err := os.CreateTemp(dir, ".memory-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.WriteString(body); err != nil {
		_ = tmp.Close()
		return 0, err
	}
	if err = tmp.Close(); err != nil {
		return 0, err
	}
	if err = os.Chmod(tmp.Name(), 0o644); err != nil {
		return 0, err
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return 0, err
	}
	return len(body), nil
}
