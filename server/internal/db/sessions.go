package db

import (
	"context"
	"time"
	"uniworker/internal/auth"
)

type Session struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Scope   string `json:"scope"`
	Current bool   `json:"current"`
	Issued  int64  `json:"issued"`
	Expires int64  `json:"expires"`
}

func (s *Store) RegisterSession(ctx context.Context, c *auth.Claims, label string) error {
	_, err := s.exec(ctx, "INSERT INTO login_sessions(jti,user_id,label,scope,issued,expires) VALUES(?,?,?,?,?,?)", c.ID, c.UserID, label, c.Scope, c.IssuedAtMs, c.ExpiresAt.Unix())
	if err == nil {
		_, _ = s.exec(ctx, "DELETE FROM login_sessions WHERE expires<=?", time.Now().Unix())
	}
	return err
}
func (s *Store) Sessions(ctx context.Context, user, current string) ([]Session, error) {
	rows, err := s.query(ctx, "SELECT l.jti,l.label,l.scope,l.issued,l.expires FROM login_sessions l JOIN users u ON u.id=l.user_id LEFT JOIN revoked_tokens r ON l.jti=r.jti WHERE l.user_id=? AND r.jti IS NULL AND l.expires>? AND l.issued>=u.token_invalid_before ORDER BY l.issued DESC", user, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var v Session
		if err = rows.Scan(&v.ID, &v.Label, &v.Scope, &v.Issued, &v.Expires); err != nil {
			return nil, err
		}
		v.Current = v.ID == current
		out = append(out, v)
	}
	return out, rows.Err()
}
