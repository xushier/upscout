package store

import "database/sql"

// AlertRule 是用户自定义的指标告警规则。
type AlertRule struct {
	ID        int64   `json:"id"`
	UPSID     int64   `json:"ups_id"`
	Metric    string  `json:"metric"`
	Op        string  `json:"op"`
	Threshold float64 `json:"threshold"`
	Duration  int     `json:"duration"`
	Level     string  `json:"level"`
	Enabled   bool    `json:"enabled"`
	CreatedAt int64   `json:"created_at"`
	UpdatedAt int64   `json:"updated_at"`
}

const alertRuleColumns = `id, ups_id, metric, op, threshold, duration, level, enabled, created_at, updated_at`

// ListAlertRules 返回告警规则；upsID 为 0 时返回全部。
func (s *Store) ListAlertRules(upsID int64) ([]AlertRule, error) {
	q := `SELECT ` + alertRuleColumns + ` FROM alert_rule`
	var args []any
	if upsID > 0 {
		q += ` WHERE ups_id=?`
		args = append(args, upsID)
	}
	q += ` ORDER BY id`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AlertRule
	for rows.Next() {
		rule, err := scanAlertRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rule)
	}
	return out, rows.Err()
}

func (s *Store) GetAlertRule(id int64) (*AlertRule, error) {
	row := s.db.QueryRow(`SELECT `+alertRuleColumns+` FROM alert_rule WHERE id=?`, id)
	rule, err := scanAlertRule(row)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	return rule, err
}

func scanAlertRule(row rowScanner) (*AlertRule, error) {
	var r AlertRule
	var enabled int
	if err := row.Scan(&r.ID, &r.UPSID, &r.Metric, &r.Op, &r.Threshold, &r.Duration, &r.Level, &enabled, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	r.Enabled = enabled == 1
	return &r, nil
}

func (s *Store) CreateAlertRule(r *AlertRule) error {
	now := nowUnix()
	res, err := s.db.Exec(`INSERT INTO alert_rule(ups_id, metric, op, threshold, duration, level, enabled, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		r.UPSID, r.Metric, r.Op, r.Threshold, r.Duration, r.Level, boolInt(r.Enabled), now, now)
	if err != nil {
		return err
	}
	r.ID, _ = res.LastInsertId()
	r.CreatedAt, r.UpdatedAt = now, now
	return nil
}

func (s *Store) UpdateAlertRule(r *AlertRule) error {
	res, err := s.db.Exec(`UPDATE alert_rule SET metric=?, op=?, threshold=?, duration=?, level=?, enabled=?, updated_at=? WHERE id=?`,
		r.Metric, r.Op, r.Threshold, r.Duration, r.Level, boolInt(r.Enabled), nowUnix(), r.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteAlertRule(id int64) error {
	res, err := s.db.Exec(`DELETE FROM alert_rule WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
