package db

import (
	"path/filepath"
	"testing"
)

func TestMigrateUserSessionTimestamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	st, err := Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// Simulate a pre-upgrade database with an existing account.
	for _, stmt := range []string{
		"ALTER TABLE users DROP COLUMN token_invalid_before",
		"INSERT INTO users(id, username, display_name, password_hash, created_at) VALUES ('old','old','Old','locked','2026-01-01')",
	} {
		if _, err := st.DB.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []int64{0, 12345} {
		if err := st.migrate(); err != nil {
			t.Fatal(err)
		}
		var got int64
		if err := st.DB.QueryRow("SELECT token_invalid_before FROM users WHERE id='old'").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("token_invalid_before = %d, want %d", got, want)
		}
		if err := st.InvalidateUserSessions(t.Context(), "old", 12345); err != nil {
			t.Fatal(err)
		}
	}
}
