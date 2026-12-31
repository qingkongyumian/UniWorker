package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"uniworker/internal/auth"
	"uniworker/internal/guard"
)

// Bootstrap initializes an empty installation without restoring sample records.
func (s *Store) Bootstrap(ctx context.Context, password string) error {
	var id string
	err := s.queryRow(ctx, "SELECT id FROM users WHERE id='u-admin'").Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		if len(strings.TrimSpace(password)) < 10 {
			return errors.New("fresh installation requires UNIWORKER_ADMIN_PASSWORD (at least 10 characters)")
		}
		hash, err := auth.HashPassword(password)
		if err != nil {
			return err
		}
		if _, err = s.exec(ctx, "INSERT INTO users (id,username,display_name,role,dept,password_hash,status,created_at) VALUES ('u-admin','admin','管理员','admin','',?,'active',?)", hash, nowStr()); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if _, err = s.exec(ctx, "INSERT INTO factories (id,code,name,region,status,created_at) VALUES ('hz-01','MAIN','我的工作区','','active',?) ON CONFLICT(id) DO NOTHING", nowStr()); err != nil {
		return err
	}
	if _, err = s.exec(ctx, "INSERT INTO factory_members (factory_id,user_id,role,dept,im_bound,created_at) VALUES ('hz-01','u-admin','管理员','','未映射',?) ON CONFLICT(factory_id,user_id) DO NOTHING", nowStr()); err != nil {
		return err
	}
	for _, r := range guard.DefaultRules {
		if _, err = s.exec(ctx, "INSERT INTO redaction_rules (id,name,pattern,replacement,enabled,hits_today) VALUES (?,?,?,?,?,0) ON CONFLICT(id) DO NOTHING", r.ID, r.Name, r.Pattern, r.Replacement, boolToInt(r.Enabled)); err != nil {
			return err
		}
	}
	return nil
}

// SaveModelSettings commits the provider, model and key together.
func (s *Store) SaveModelSettings(ctx context.Context, endpoint, model, key string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	values := map[string]string{"llm_base_url": endpoint, "llm_model": model}
	if key != "" {
		enc, err := s.encryptSecret(key)
		if err != nil {
			return err
		}
		values["llm_api_key"] = enc
	}
	for k, v := range values {
		if _, err := tx.ExecContext(ctx, s.q("INSERT INTO app_settings(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v"), k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}
