package store

import (
	"database/sql"
	"math"
)

// InsertSample 写入一条原始采样（同时间戳冲突时忽略）。
func (s *Store) InsertSample(sm Sample) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO sample(ups_id, ts, status, linev, loadpct, bcharge, timeleft, battv, itemp, numxfers, tonbatt)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		sm.UPSID, sm.TS, sm.Status, sm.LineV, sm.LoadPct, sm.BCharge, sm.TimeLeft, sm.BattV, sm.ITemp, sm.NumXfers, sm.TOnBatt)
	return err
}

// QueryRaw 查询原始采样。
func (s *Store) QueryRaw(upsID, from, to int64) ([]Sample, error) {
	rows, err := s.db.Query(`SELECT ups_id, ts, status, linev, loadpct, bcharge, timeleft, battv, itemp, numxfers, tonbatt
		FROM sample WHERE ups_id=? AND ts>=? AND ts<=? ORDER BY ts`, upsID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSamples(rows)
}

// QueryAgg 查询聚合数据，并按 bucket 的整数倍做二次聚合（自适应降采样）。
func (s *Store) QueryAgg(upsID, from, to, bucket int64) ([]Sample, error) {
	if bucket < 300 {
		bucket = 300
	}
	rows, err := s.db.Query(`
		SELECT (bucket / ?) * ? AS ts,
		       AVG(linev_avg), AVG(loadpct_avg), AVG(bcharge_avg), AVG(timeleft_avg), AVG(battv_avg), AVG(itemp_avg),
		       CASE MAX(CASE status WHEN 'LOWBATT' THEN 3 WHEN 'ONBATT' THEN 2 WHEN 'ONLINE' THEN 1 ELSE 0 END)
		            WHEN 3 THEN 'LOWBATT' WHEN 2 THEN 'ONBATT' WHEN 1 THEN 'ONLINE' ELSE 'UNKNOWN' END
		FROM sample_agg
		WHERE ups_id=? AND bucket>=? AND bucket<=?
		GROUP BY bucket / ? ORDER BY ts`,
		bucket, bucket, upsID, from, to, bucket)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSamplesAgg(rows)
}

func scanSamples(rows *sql.Rows) ([]Sample, error) {
	out := make([]Sample, 0, 256)
	for rows.Next() {
		var sm Sample
		if err := rows.Scan(&sm.UPSID, &sm.TS, &sm.Status, &sm.LineV, &sm.LoadPct, &sm.BCharge, &sm.TimeLeft, &sm.BattV, &sm.ITemp, &sm.NumXfers, &sm.TOnBatt); err != nil {
			return nil, err
		}
		out = append(out, sm)
	}
	return out, rows.Err()
}

func scanSamplesAgg(rows *sql.Rows) ([]Sample, error) {
	out := make([]Sample, 0, 256)
	for rows.Next() {
		var sm Sample
		var avg [6]sql.NullFloat64
		if err := rows.Scan(&sm.TS, &avg[0], &avg[1], &avg[2], &avg[3], &avg[4], &avg[5], &sm.Status); err != nil {
			return nil, err
		}
		sm.LineV = nullFloatPtr(avg[0])
		sm.LoadPct = nullFloatPtr(avg[1])
		sm.BCharge = nullFloatPtr(avg[2])
		sm.TimeLeft = nullFloatPtr(avg[3])
		sm.BattV = nullFloatPtr(avg[4])
		sm.ITemp = nullFloatPtr(avg[5])
		out = append(out, sm)
	}
	return out, rows.Err()
}

func nullFloatPtr(v sql.NullFloat64) *float64 {
	if !v.Valid || math.IsNaN(v.Float64) {
		return nil
	}
	f := v.Float64
	return &f
}

// Aggregate 将 [from, to) 区间的原始采样聚合进 5 分钟桶（幂等）。
func (s *Store) Aggregate(from, to int64) error {
	_, err := s.db.Exec(`
		INSERT INTO sample_agg(ups_id, bucket, linev_avg, loadpct_avg, bcharge_avg, timeleft_avg, battv_avg, itemp_avg, status)
		SELECT ups_id, (ts / 300) * 300,
		       AVG(linev), AVG(loadpct), AVG(bcharge), AVG(timeleft), AVG(battv), AVG(itemp),
		       CASE MAX(CASE status WHEN 'LOWBATT' THEN 3 WHEN 'ONBATT' THEN 2 WHEN 'ONLINE' THEN 1 ELSE 0 END)
		            WHEN 3 THEN 'LOWBATT' WHEN 2 THEN 'ONBATT' WHEN 1 THEN 'ONLINE' ELSE 'UNKNOWN' END
		FROM sample
		WHERE ts >= ? AND ts < ?
		GROUP BY ups_id, ts / 300
		ON CONFLICT(ups_id, bucket) DO UPDATE SET
			linev_avg=excluded.linev_avg, loadpct_avg=excluded.loadpct_avg, bcharge_avg=excluded.bcharge_avg,
			timeleft_avg=excluded.timeleft_avg, battv_avg=excluded.battv_avg, itemp_avg=excluded.itemp_avg,
			status=excluded.status`,
		from, to)
	return err
}

// Cleanup 按保留策略删除过期数据。
func (s *Store) Cleanup(sampleBefore, aggBefore, eventBefore int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM sample WHERE ts < ?`, sampleBefore); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM sample_agg WHERE bucket < ?`, aggBefore); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM event WHERE created_at < ?`, eventBefore); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM event WHERE id NOT IN (SELECT id FROM event ORDER BY id DESC LIMIT 1000)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM session WHERE expires_at < ?`, nowUnix()); err != nil {
		return err
	}
	return tx.Commit()
}
