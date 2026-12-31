package db

import (
	"path/filepath"
	"testing"
	"uniworker/internal/auth"
)

func TestProductionBootstrap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prod.db")
	for i := 0; i < 2; i++ {
		st, err := Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Bootstrap(t.Context(), "bootstrap-only-123"); err != nil {
			t.Fatal(err)
		}
		var count int
		for table, want := range map[string]int{"users": 1, "factories": 1, "factory_members": 1, "tasks": 0, "approvals": 0, "employees": 0, "mcp_connectors": 0, "runners": 0, "im_bindings": 0, "dwd_contract_signed": 0, "knowledge_chunks": 0} {
			if err := st.DB.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil || count != want {
				t.Fatalf("%s got %d want %d err=%v", table, count, want, err)
			}
		}
		if i == 0 {
			h, _ := auth.HashPassword("changed-123456")
			if err := st.UpdateUserPassword(t.Context(), "u-admin", h); err != nil {
				t.Fatal(err)
			}
		} else {
			u, err := st.GetUserByID(t.Context(), "u-admin")
			if err != nil || !auth.CheckPassword(u.PasswordHash, "changed-123456") {
				t.Fatal("password changed on restart")
			}
		}
		st.Close()
	}
}
