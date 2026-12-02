package store

import (
	"database/sql"
	"errors"
)

// AdminUser 是单管理员账号。
type AdminUser struct {
	Username     string
	PasswordHash string
}

// GetAdmin 读取管理员账号，不存在时返回 ErrNotFound。
func (s *Store) GetAdmin() (*AdminUser, error) {
	var u AdminUser
	err := s.db.QueryRow(`SELECT username, password_hash FROM admin_user WHERE id=1`).Scan(&u.Username, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// CreateAdmin 初始化管理员账号。
func (s *Store) CreateAdmin(username, passwordHash string) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO admin_user(id, username, password_hash, updated_at) VALUES(1,?,?,?)`, username, passwordHash, nowUnix())
	return err
}

// UpdateAdmin 更新账号与密码哈希。
func (s *Store) UpdateAdmin(username, passwordHash string) error {
	_, err := s.db.Exec(`UPDATE admin_user SET username=?, password_hash=?, updated_at=? WHERE id=1`, username, passwordHash, nowUnix())
	return err
}

// CreateSession 写入登录会话。
func (s *Store) CreateSession(id, tokenHash string, expiresAt int64) error {
	_, err := s.db.Exec(`INSERT INTO session(id, token_hash, created_at, expires_at) VALUES(?,?,?,?)`, id, tokenHash, nowUnix(), expiresAt)
	return err
}

// FindSession 按 token 哈希查找未过期会话。
func (s *Store) FindSession(tokenHash string) (id string, expiresAt int64, err error) {
	err = s.db.QueryRow(`SELECT id, expires_at FROM session WHERE token_hash=? AND expires_at>?`, tokenHash, nowUnix()).Scan(&id, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, ErrNotFound
	}
	return id, expiresAt, err
}

// DeleteSession 删除会话。
func (s *Store) DeleteSession(id string) error {
	_, err := s.db.Exec(`DELETE FROM session WHERE id=?`, id)
	return err
}

// ExtendSession 滑动续期。
func (s *Store) ExtendSession(id string, expiresAt int64) error {
	_, err := s.db.Exec(`UPDATE session SET expires_at=? WHERE id=?`, expiresAt, id)
	return err
}

// ListAPITokens 返回全部 Token（不含哈希）。
func (s *Store) ListAPITokens() ([]APIToken, error) {
	rows, err := s.db.Query(`SELECT id, name, created_at, last_used_at FROM api_token ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIToken
	for rows.Next() {
		var t APIToken
		var last sql.NullInt64
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt, &last); err != nil {
			return nil, err
		}
		if last.Valid {
			v := last.Int64
			t.LastUsedAt = &v
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateAPIToken 保存 Token 哈希。
func (s *Store) CreateAPIToken(name, tokenHash string) (*APIToken, error) {
	now := nowUnix()
	res, err := s.db.Exec(`INSERT INTO api_token(name, token_hash, created_at) VALUES(?,?,?)`, name, tokenHash, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &APIToken{ID: id, Name: name, CreatedAt: now}, nil
}

// DeleteAPIToken 删除 Token。
func (s *Store) DeleteAPIToken(id int64) error {
	res, err := s.db.Exec(`DELETE FROM api_token WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// FindAPIToken 按哈希校验 Token 并更新最后使用时间。
func (s *Store) FindAPIToken(tokenHash string) (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM api_token WHERE token_hash=?`, tokenHash).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	_, _ = s.db.Exec(`UPDATE api_token SET last_used_at=? WHERE id=?`, nowUnix(), id)
	return id, nil
}
