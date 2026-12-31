package db

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"time"
)

type Chat struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Employee string `json:"employee"`
	Version  int    `json:"version"`
	Pinned   bool   `json:"pinned"`
	Archived bool   `json:"archived"`
}
type ChatTurn struct {
	Version int    `json:"version"`
	Prompt  string `json:"prompt"`
	Answer  string `json:"answer"`
	Model   string `json:"model"`
	At      string `json:"at"`
}

func (s *Store) Chats(ctx context.Context, uid string) ([]Chat, error) {
	rows, err := s.query(ctx, "SELECT id,title,employee_id,version,pinned,archived FROM private_chats WHERE user_id=? ORDER BY pinned DESC,modified DESC", uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Chat{}
	for rows.Next() {
		var c Chat
		if err = rows.Scan(&c.ID, &c.Title, &c.Employee, &c.Version, &c.Pinned, &c.Archived); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (s *Store) ChatTurns(ctx context.Context, uid, id string, before int) ([]ChatTurn, error) {
	rows, err := s.query(ctx, "SELECT t.version,t.prompt,t.answer,t.model,t.at_time FROM private_turns t JOIN private_chats c ON c.id=t.chat_id WHERE c.user_id=? AND t.chat_id=? AND (?=0 OR t.version<?) ORDER BY t.version DESC LIMIT 12", uid, id, before, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChatTurn{}
	for rows.Next() {
		var t ChatTurn
		if err = rows.Scan(&t.Version, &t.Prompt, &t.Answer, &t.Model, &t.At); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s *Store) ToggleChat(ctx context.Context, uid, id, flag string) error {
	if flag != "archived" && flag != "pinned" {
		return errors.New("无效操作")
	}
	res, err := s.exec(ctx, "UPDATE private_chats SET "+flag+"=1-"+flag+" WHERE user_id=? AND id=? AND lease<?", uid, id, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("会话不可用或正在回复")
	}
	return nil
}
func (s *Store) ClaimChat(ctx context.Context, uid string, c *Chat) (int64, error) {
	now := time.Now().UnixMilli()
	lease := now + 180000
	if c.ID == "" {
		c.ID = uuid.NewString()
		c.Version = 0
		_, err := s.exec(ctx, "INSERT INTO private_chats(id,user_id,employee_id,title,version,modified,lease) VALUES(?,?,?,?,0,?,?)", c.ID, uid, c.Employee, c.Title, nowStr(), lease)
		return lease, err
	}
	res, err := s.exec(ctx, "UPDATE private_chats SET lease=? WHERE user_id=? AND id=? AND employee_id=? AND version=? AND lease<? AND archived=0", lease, uid, c.ID, c.Employee, c.Version, now)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, errors.New("私聊已更新或正在回复，请刷新")
	}
	return lease, nil
}
func (s *Store) ReleaseChat(ctx context.Context, uid string, c Chat, lease int64) {
	if c.Version == 0 {
		_, _ = s.exec(ctx, "DELETE FROM private_chats WHERE id=? AND user_id=? AND version=0 AND lease=?", c.ID, uid, lease)
		return
	}
	_, _ = s.exec(ctx, "UPDATE private_chats SET lease=0 WHERE id=? AND user_id=? AND lease=?", c.ID, uid, lease)
}
func (s *Store) FinishChat(ctx context.Context, uid string, c Chat, lease int64, prompt string, d Delivery) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stamp := nowStr()
	res, err := tx.ExecContext(ctx, s.q("UPDATE private_chats SET version=version+1,modified=?,lease=0 WHERE user_id=? AND id=? AND version=? AND lease=?"), stamp, uid, c.ID, c.Version, lease)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("私聊已发生变化")
	}
	_, err = tx.ExecContext(ctx, s.q("INSERT INTO private_turns(chat_id,version,prompt,answer,model,at_time) VALUES(?,?,?,?,?,?)"), c.ID, c.Version+1, prompt, d.Result, d.Model, stamp)
	if err != nil {
		return err
	}
	return tx.Commit()
}
