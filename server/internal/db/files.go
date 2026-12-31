package db

import (
	"context"
	"errors"
	"github.com/google/uuid"
)

const FileBudget = 20 << 20

type WorkFile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Owner string `json:"owner"`
	Size  int    `json:"size"`
	Mime  string `json:"mime"`
	At    string `json:"at"`
}

func (s *Store) WorkFiles(ctx context.Context, item, user string) ([]WorkFile, int, error) {
	var used int
	if err := s.queryRow(ctx, "SELECT COALESCE(SUM(size_bytes),0) FROM work_files WHERE user_id=?", user).Scan(&used); err != nil {
		return nil, 0, err
	}
	rows, err := s.query(ctx, "SELECT id,name,user_id,size_bytes,mime,created_at FROM work_files WHERE item_id=? ORDER BY created_at DESC", item)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	files := []WorkFile{}
	for rows.Next() {
		var f WorkFile
		if err = rows.Scan(&f.ID, &f.Name, &f.Owner, &f.Size, &f.Mime, &f.At); err != nil {
			return nil, 0, err
		}
		files = append(files, f)
	}
	return files, used, rows.Err()
}
func (s *Store) SaveWorkFile(ctx context.Context, item, user, name, mime string, b []byte) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, s.q("UPDATE users SET status=status WHERE id=?"), user); err != nil {
		return "", err
	}
	var used, count int
	if err = tx.QueryRowContext(ctx, s.q("SELECT COALESCE(SUM(size_bytes),0),COUNT(*) FROM work_files WHERE user_id=?"), user).Scan(&used, &count); err != nil {
		return "", err
	}
	if used+len(b) > FileBudget || count >= 200 {
		return "", errors.New("已达到个人附件上限")
	}
	id := uuid.NewString()
	if _, err = tx.ExecContext(ctx, s.q("INSERT INTO work_files(id,item_id,user_id,name,mime,size_bytes,content,created_at) VALUES(?,?,?,?,?,?,?,?)"), id, item, user, name, mime, len(b), b, nowStr()); err != nil {
		return "", err
	}
	return id, tx.Commit()
}
func (s *Store) ReadWorkFile(ctx context.Context, item, id string) ([]byte, error) {
	var b []byte
	err := s.queryRow(ctx, "SELECT content FROM work_files WHERE id=? AND item_id=?", id, item).Scan(&b)
	return b, err
}
func (s *Store) RemoveWorkFile(ctx context.Context, item, id string) error {
	_, err := s.exec(ctx, "DELETE FROM work_files WHERE id=? AND item_id=?", id, item)
	return err
}
