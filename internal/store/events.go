package store

import (
	"database/sql"
	"strings"
)

// CreateEvent 写入事件并返回完整记录。
func (s *Store) CreateEvent(upsID *int64, typ, level, message, detail string, notified bool) (*Event, error) {
	now := nowUnix()
	res, err := s.db.Exec(`INSERT INTO event(ups_id, type, level, message, detail, created_at, notified) VALUES(?,?,?,?,?,?,?)`,
		upsID, typ, level, message, nullString(detail), now, boolInt(notified))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Event{ID: id, UPSID: upsID, Type: typ, Level: level, Message: message, Detail: detail, CreatedAt: now, Notified: notified}, nil
}

// ListEvents 按过滤条件倒序查询事件。
func (s *Store) ListEvents(limit int, beforeID int64, level string, upsID int64) ([]Event, bool, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var where []string
	var args []any
	if beforeID > 0 {
		where = append(where, "id < ?")
		args = append(args, beforeID)
	}
	if level != "" {
		where = append(where, "level = ?")
		args = append(args, level)
	}
	if upsID > 0 {
		where = append(where, "ups_id = ?")
		args = append(args, upsID)
	}
	q := `SELECT id, ups_id, type, level, message, COALESCE(detail,''), created_at, notified FROM event`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit+1)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var notified int
		var ups sql.NullInt64
		if err := rows.Scan(&e.ID, &ups, &e.Type, &e.Level, &e.Message, &e.Detail, &e.CreatedAt, &notified); err != nil {
			return nil, false, err
		}
		if ups.Valid {
			id := ups.Int64
			e.UPSID = &id
		}
		e.Notified = notified == 1
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	return out, hasMore, nil
}

// CountEventsByTypeLevel 返回按 type + level 分组的事件总数，用于 Prometheus。
func (s *Store) CountEventsByTypeLevel() (map[[2]string]int64, error) {
	rows, err := s.db.Query(`SELECT type, level, COUNT(*) FROM event GROUP BY type, level`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[[2]string]int64{}
	for rows.Next() {
		var typ, level string
		var n int64
		if err := rows.Scan(&typ, &level, &n); err != nil {
			return nil, err
		}
		out[[2]string{typ, level}] = n
	}
	return out, rows.Err()
}

// MarkEventNotified 标记事件已推送。
func (s *Store) MarkEventNotified(id int64) error {
	_, err := s.db.Exec(`UPDATE event SET notified=1 WHERE id=?`, id)
	return err
}

// HasEventSince 判断指定 UPS 在 since 之后是否产生过某类事件，用于低频提醒去重。
func (s *Store) HasEventSince(upsID int64, typ string, since int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(1) FROM event WHERE ups_id=? AND type=? AND created_at>=?`, upsID, typ, since).Scan(&n)
	return n > 0, err
}

// ListEventsForExport 按时间范围、级别与 UPS 查询用于导出的事件，最多返回 limit 条。
func (s *Store) ListEventsForExport(from, to int64, level string, upsID int64, limit int) ([]Event, error) {
	if limit <= 0 || limit > 100000 {
		limit = 100000
	}
	var where []string
	var args []any
	if from > 0 {
		where = append(where, "created_at >= ?")
		args = append(args, from)
	}
	if to > 0 {
		where = append(where, "created_at <= ?")
		args = append(args, to)
	}
	if level != "" {
		where = append(where, "level = ?")
		args = append(args, level)
	}
	if upsID > 0 {
		where = append(where, "ups_id = ?")
		args = append(args, upsID)
	}
	q := `SELECT id, ups_id, type, level, message, COALESCE(detail,''), created_at, notified FROM event`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var notified int
		var ups sql.NullInt64
		if err := rows.Scan(&e.ID, &ups, &e.Type, &e.Level, &e.Message, &e.Detail, &e.CreatedAt, &notified); err != nil {
			return nil, err
		}
		if ups.Valid {
			id := ups.Int64
			e.UPSID = &id
		}
		e.Notified = notified == 1
		out = append(out, e)
	}
	return out, rows.Err()
}

// EventDigestStats 是事件窗口内的汇总数据。
type EventDigestStats struct {
	Events        int64
	Critical      int64
	Warning       int64
	Outages       int64
	OutageSeconds int64
}

// DigestStats 统计 since 之后的事件数量、级别分布与断电时长。
// 断电时长按同一 UPS 的 ups.power.out / ups.power.back 事件配对计算。
func (s *Store) DigestStats(since int64) (EventDigestStats, error) {
	var out EventDigestStats
	err := s.db.QueryRow(`SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN level='critical' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN level='warning' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN type='ups.power.out' THEN 1 ELSE 0 END), 0)
		FROM event WHERE created_at>=?`, since).
		Scan(&out.Events, &out.Critical, &out.Warning, &out.Outages)
	if err != nil {
		return out, err
	}

	rows, err := s.db.Query(`SELECT ups_id, type, created_at FROM event
		WHERE created_at>=? AND type IN ('ups.power.out','ups.power.back')
		ORDER BY ups_id, created_at, id`, since)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	starts := map[int64]int64{}
	for rows.Next() {
		var ups sql.NullInt64
		var typ string
		var ts int64
		if err := rows.Scan(&ups, &typ, &ts); err != nil {
			return out, err
		}
		key := ups.Int64
		switch typ {
		case "ups.power.out":
			if starts[key] == 0 {
				starts[key] = ts
			}
		case "ups.power.back":
			if start := starts[key]; start > 0 && ts > start {
				out.OutageSeconds += ts - start
			}
			delete(starts, key)
		}
	}
	return out, rows.Err()
}
