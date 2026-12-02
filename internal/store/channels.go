package store

import (
	"database/sql"
	"errors"
)

// ListChannels 返回全部通知渠道。
func (s *Store) ListChannels() ([]Channel, error) {
	rows, err := s.db.Query(`SELECT id, name, type, config, enabled, min_level, cooldown, created_at FROM channel ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Channel
	for rows.Next() {
		var c Channel
		var enabled int
		if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.Config, &enabled, &c.MinLevel, &c.Cooldown, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.Enabled = enabled == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetChannel 按 id 读取渠道。
func (s *Store) GetChannel(id int64) (*Channel, error) {
	var c Channel
	var enabled int
	err := s.db.QueryRow(`SELECT id, name, type, config, enabled, min_level, cooldown, created_at FROM channel WHERE id=?`, id).
		Scan(&c.ID, &c.Name, &c.Type, &c.Config, &enabled, &c.MinLevel, &c.Cooldown, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.Enabled = enabled == 1
	return &c, nil
}

// CreateChannel 新增渠道。
func (s *Store) CreateChannel(c *Channel) error {
	now := nowUnix()
	res, err := s.db.Exec(`INSERT INTO channel(name, type, config, enabled, min_level, cooldown, created_at) VALUES(?,?,?,?,?,?,?)`,
		c.Name, c.Type, c.Config, boolInt(c.Enabled), c.MinLevel, c.Cooldown, now)
	if err != nil {
		return err
	}
	c.ID, _ = res.LastInsertId()
	c.CreatedAt = now
	return nil
}

// UpdateChannel 修改渠道。
func (s *Store) UpdateChannel(c *Channel) error {
	res, err := s.db.Exec(`UPDATE channel SET name=?, type=?, config=?, enabled=?, min_level=?, cooldown=? WHERE id=?`,
		c.Name, c.Type, c.Config, boolInt(c.Enabled), c.MinLevel, c.Cooldown, c.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteChannel 删除渠道。
func (s *Store) DeleteChannel(id int64) error {
	res, err := s.db.Exec(`DELETE FROM channel WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
