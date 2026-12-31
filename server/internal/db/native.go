package db

import (
	"context"
	"errors"
)

func (s *Store) LinkedConversation(ctx context.Context, binding, chat, user, task string) bool {
	var n int
	return s.queryRow(ctx, "SELECT 1 FROM im_inbox_events WHERE binding_id=? AND chat_id=? AND sender_ext_id=? AND task_id=? AND status='linked' LIMIT 1", binding, chat, user, task).Scan(&n) == nil
}
func (s *Store) BotKey(ctx context.Context, id string) (string, error) {
	var raw string
	if err := s.queryRow(ctx, "SELECT secret_ref FROM im_bindings WHERE id=?", id).Scan(&raw); err != nil {
		return "", err
	}
	return s.decryptSecret(raw)
}
func (s *Store) ConfigureBot(ctx context.Context, id, mode, tenant, key string) error {
	var provider, old string
	var users int
	if err := s.queryRow(ctx, "SELECT channel,external_tenant_key,(SELECT COUNT(*) FROM im_user_identities WHERE external_account_scope=?) FROM im_bindings WHERE id=?", id, id).Scan(&provider, &old, &users); err != nil {
		return err
	}
	if mode != "native" && mode != "off" {
		return errors.New("未知连接模式")
	}
	status := "disabled"
	if mode == "native" {
		if users == 0 {
			return errors.New("请先绑定发送人")
		}
		if old != "" && tenant != old {
			return errors.New("切换企业须新建绑定并重新映射成员")
		}
		if provider != "wecom" && tenant == "" {
			return errors.New("请填写企业租户标识")
		}
		if key == "" {
			if v, err := s.BotKey(ctx, id); v == "" || err != nil {
				return errors.New("缺少可用密钥")
			}
		}
		status = "connecting"
	} else {
		tenant = old
		key = ""
	}
	encrypted, err := s.encryptSecret(key)
	if err != nil {
		return err
	}
	_, err = s.exec(ctx, "UPDATE im_bindings SET enabled=?,route_mode=?,status=?,external_tenant_key=?,secret_ref=CASE WHEN ?='' THEN secret_ref ELSE ? END,updated_at=? WHERE id=?", boolToInt(mode == "native"), mode, status, tenant, encrypted, encrypted, nowStr(), id)
	return err
}
func (s *Store) BotStatus(ctx context.Context, id, status string) {
	_, _ = s.exec(ctx, "UPDATE im_bindings SET status=? WHERE id=? AND route_mode='native' AND enabled=1", status, id)
}
func (s *Store) BotActive(ctx context.Context, id string) bool {
	var n int
	return s.queryRow(ctx, "SELECT 1 FROM im_bindings WHERE id=? AND route_mode='native' AND enabled=1", id).Scan(&n) == nil
}
func (s *Store) FailInbound(ctx context.Context, binding, msg string) {
	_, _ = s.exec(ctx, "UPDATE im_inbox_events SET status='failed' WHERE binding_id=? AND external_msg_id=? AND status='accepted'", binding, msg)
}

type SenderMapping struct {
	ID       string `json:"id"`
	External string `json:"external"`
	User     string `json:"user"`
}

func (s *Store) Senders(ctx context.Context, id string, archived bool) ([]SenderMapping, error) {
	rows, err := s.query(ctx, "SELECT i.id,i.external_user_id,i.user_id FROM im_user_identities i JOIN im_bindings b ON b.id=i.external_account_scope AND b.channel=i.channel WHERE b.id=? AND i.archived_at"+map[bool]string{true: "<>''", false: "=''"}[archived]+" ORDER BY i.created_at", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SenderMapping{}
	for rows.Next() {
		var m SenderMapping
		if err = rows.Scan(&m.ID, &m.External, &m.User); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
// SetSenderArchived archives or restores a sender mapping. An archived mapping stops routing new
// messages but keeps the external account id, so restoring needs no re-typing.
func (s *Store) SetSenderArchived(ctx context.Context, id, mapping string, archived bool) bool {
	at, cond := "", "archived_at<>''"
	if archived {
		at, cond = nowStr(), "archived_at=''"
	}
	result, err := s.exec(ctx, "UPDATE im_user_identities SET archived_at=? WHERE id=? AND external_account_scope=? AND channel IN (SELECT channel FROM im_bindings WHERE id=?) AND "+cond, at, mapping, id, id)
	if err != nil {
		return false
	}
	n, err := result.RowsAffected()
	return err == nil && n == 1
}
