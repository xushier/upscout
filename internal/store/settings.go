package store

import "strconv"

// Settings 是全局设置（带类型）。
type Settings struct {
	Mode          string  `json:"appearance.mode"`
	Theme         string  `json:"appearance.theme"`
	Interval      int     `json:"collect.interval"`
	Timeout       int     `json:"collect.timeout"`
	FailThreshold int     `json:"collect.fail_threshold"`
	BatteryLow    float64 `json:"alert.battery_low"`
	RuntimeLow    float64 `json:"alert.runtime_low"`
	BatteryAge    int     `json:"alert.battery_age_months"`
	SampleDays    int     `json:"retain.sample_days"`
	AggDays       int     `json:"retain.agg_days"`
	// DigestEnabled 控制是否启用每日巡检摘要。
	DigestEnabled bool `json:"notify.digest_enabled"`
	// DigestHour 是每日摘要的发送小时（0-23，服务器本地时区）。
	DigestHour int `json:"notify.digest_hour"`
	// DigestLast 是最近一次发送摘要的日期（YYYY-MM-DD），仅内部使用。
	DigestLast string `json:"-"`
}

// DefaultSettings 返回内置默认值，同时作为解析失败时的兜底。
func DefaultSettings() Settings {
	return Settings{
		Mode: "system", Theme: "blue",
		Interval: 10, Timeout: 3, FailThreshold: 3,
		BatteryLow: 20, RuntimeLow: 5,
		BatteryAge: 36,
		SampleDays: 7, AggDays: 365,
		DigestEnabled: false, DigestHour: 8,
	}
}

func (s *Store) rawSettings() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM setting`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

// GetSettings 读取全局设置。
func (s *Store) GetSettings() (Settings, error) {
	m, err := s.rawSettings()
	if err != nil {
		return Settings{}, err
	}
	cfg := DefaultSettings()
	if v, ok := m["appearance.mode"]; ok && v != "" {
		cfg.Mode = v
	}
	if v, ok := m["appearance.theme"]; ok && v != "" {
		cfg.Theme = v
	}
	cfg.Interval = intValue(m, "collect.interval", cfg.Interval)
	cfg.Timeout = intValue(m, "collect.timeout", cfg.Timeout)
	cfg.FailThreshold = intValue(m, "collect.fail_threshold", cfg.FailThreshold)
	cfg.BatteryLow = floatValue(m, "alert.battery_low", cfg.BatteryLow)
	cfg.RuntimeLow = floatValue(m, "alert.runtime_low", cfg.RuntimeLow)
	cfg.BatteryAge = intValue(m, "alert.battery_age_months", cfg.BatteryAge)
	cfg.SampleDays = intValue(m, "retain.sample_days", cfg.SampleDays)
	cfg.AggDays = intValue(m, "retain.agg_days", cfg.AggDays)
	if v, ok := m["notify.digest_enabled"]; ok {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.DigestEnabled = b
		}
	}
	cfg.DigestHour = intValue(m, "notify.digest_hour", cfg.DigestHour)
	if v, ok := m["notify.digest_last"]; ok {
		cfg.DigestLast = v
	}
	return cfg, nil
}

func intValue(m map[string]string, key string, def int) int {
	if v, ok := m[key]; ok {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func floatValue(m map[string]string, key string, def float64) float64 {
	if v, ok := m[key]; ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

// SaveSettings 将设置整体写入。
func (s *Store) SaveSettings(cfg Settings) error {
	values := map[string]string{
		"appearance.mode":          cfg.Mode,
		"appearance.theme":         cfg.Theme,
		"collect.interval":         strconv.Itoa(cfg.Interval),
		"collect.timeout":          strconv.Itoa(cfg.Timeout),
		"collect.fail_threshold":   strconv.Itoa(cfg.FailThreshold),
		"alert.battery_low":        strconv.FormatFloat(cfg.BatteryLow, 'f', -1, 64),
		"alert.runtime_low":        strconv.FormatFloat(cfg.RuntimeLow, 'f', -1, 64),
		"alert.battery_age_months": strconv.Itoa(cfg.BatteryAge),
		"retain.sample_days":       strconv.Itoa(cfg.SampleDays),
		"retain.agg_days":          strconv.Itoa(cfg.AggDays),
		"notify.digest_enabled":    strconv.FormatBool(cfg.DigestEnabled),
		"notify.digest_hour":       strconv.Itoa(cfg.DigestHour),
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range values {
		if _, err := tx.Exec(`INSERT INTO setting(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveDigestLast 记录最近一次发送每日摘要的日期，避免同一天重复发送。
func (s *Store) SaveDigestLast(date string) error {
	_, err := s.db.Exec(`INSERT INTO setting(key, value) VALUES('notify.digest_last', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, date)
	return err
}

// SaveAppearance 只更新外观设置，供前端快速切换主题。
func (s *Store) SaveAppearance(mode, theme string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range map[string]string{"appearance.mode": mode, "appearance.theme": theme} {
		if _, err := tx.Exec(`INSERT INTO setting(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}
