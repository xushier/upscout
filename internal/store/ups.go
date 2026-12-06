package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("记录不存在")
	ErrConflict = errors.New("记录已存在")
)

const (
	// ProtocolApcupsd 使用 apcupsd NIS 协议采集。
	ProtocolApcupsd = "apcupsd"
	// ProtocolNUT 使用 NUT upsd 协议采集。
	ProtocolNUT = "nut"
)

// UPS 表示一个采集端点。
type UPS struct {
	ID         int64
	Name       string
	Host       string
	Port       int
	Protocol   string
	NutName    string
	Role       string
	MasterHost string
	ParentID   sql.NullInt64
	LinkState  sql.NullString
	LastSerial sql.NullString
	// BatteryDate 是用户手动设置的电池安装日期（YYYY-MM-DD），优先于设备上报值。
	BatteryDate string
	// MutedUntil 是告警静默截止时间戳（Unix 秒），0 表示未静默。
	MutedUntil int64
	// MuteReason 是静默原因，仅用于展示。
	MuteReason string
	Enabled    bool
	CreatedAt  int64
	UpdatedAt  int64
}

// Sample 是一条采样记录。
type Sample struct {
	UPSID    int64    `json:"-"`
	TS       int64    `json:"ts"`
	Status   string   `json:"status"`
	LineV    *float64 `json:"linev"`
	LoadPct  *float64 `json:"loadpct"`
	BCharge  *float64 `json:"bcharge"`
	TimeLeft *float64 `json:"timeleft"`
	BattV    *float64 `json:"battv"`
	ITemp    *float64 `json:"itemp"`
	NumXfers *int64   `json:"numxfers,omitempty"`
	TOnBatt  *int64   `json:"tonbatt,omitempty"`
}

// Event 是一条事件记录。
type Event struct {
	ID        int64  `json:"id"`
	UPSID     *int64 `json:"ups_id"`
	Type      string `json:"type"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	Detail    string `json:"-"`
	CreatedAt int64  `json:"created_at"`
	Notified  bool   `json:"notified"`
}

// Channel 是通知渠道。
type Channel struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Config    string `json:"config"`
	Enabled   bool   `json:"enabled"`
	MinLevel  string `json:"min_level"`
	Cooldown  int    `json:"cooldown"`
	CreatedAt int64  `json:"created_at"`
}

// APIToken 是外部调用令牌（不含明文）。
type APIToken struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt *int64 `json:"last_used_at"`
}

func nowUnix() int64 { return time.Now().Unix() }

func (s *Store) ListUps() ([]UPS, error) {
	rows, err := s.db.Query(`SELECT id, name, host, port, COALESCE(protocol,'apcupsd'), COALESCE(nut_name,'ups'), role, COALESCE(master_host,''), parent_id, link_state, last_serial, COALESCE(battery_date,''), muted_until, COALESCE(mute_reason,''), enabled, created_at, updated_at FROM ups ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UPS
	for rows.Next() {
		var u UPS
		var enabled int
		if err := rows.Scan(&u.ID, &u.Name, &u.Host, &u.Port, &u.Protocol, &u.NutName, &u.Role, &u.MasterHost, &u.ParentID, &u.LinkState, &u.LastSerial, &u.BatteryDate, &u.MutedUntil, &u.MuteReason, &enabled, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		u.Enabled = enabled == 1
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) GetUps(id int64) (*UPS, error) {
	row := s.db.QueryRow(`SELECT id, name, host, port, COALESCE(protocol,'apcupsd'), COALESCE(nut_name,'ups'), role, COALESCE(master_host,''), parent_id, link_state, last_serial, COALESCE(battery_date,''), muted_until, COALESCE(mute_reason,''), enabled, created_at, updated_at FROM ups WHERE id = ?`, id)
	return scanUps(row)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUps(row rowScanner) (*UPS, error) {
	var u UPS
	var enabled int
	err := row.Scan(&u.ID, &u.Name, &u.Host, &u.Port, &u.Protocol, &u.NutName, &u.Role, &u.MasterHost, &u.ParentID, &u.LinkState, &u.LastSerial, &u.BatteryDate, &u.MutedUntil, &u.MuteReason, &enabled, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Enabled = enabled == 1
	return &u, nil
}

func (s *Store) upsExists(host string, port int, protocol, nutName string, excludeID int64) (bool, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM ups WHERE host = ? AND port = ? AND protocol = ? AND nut_name = ? AND id <> ? LIMIT 1`, host, port, protocol, nutName, excludeID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func normalizeUps(u *UPS) {
	u.Protocol = strings.ToLower(strings.TrimSpace(u.Protocol))
	if u.Protocol == "" {
		u.Protocol = ProtocolApcupsd
	}
	u.NutName = strings.TrimSpace(u.NutName)
	if u.NutName == "" {
		u.NutName = "ups"
	}
}

func (s *Store) CreateUps(u *UPS) error {
	normalizeUps(u)
	exists, err := s.upsExists(u.Host, u.Port, u.Protocol, u.NutName, 0)
	if err != nil {
		return err
	}
	if exists {
		return ErrConflict
	}
	now := nowUnix()
	res, err := s.db.Exec(`INSERT INTO ups(name, host, port, protocol, nut_name, battery_date, role, master_host, enabled, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		u.Name, u.Host, u.Port, u.Protocol, u.NutName, nullString(u.BatteryDate), u.Role, nullString(u.MasterHost), boolInt(u.Enabled), now, now)
	if err != nil {
		return err
	}
	u.ID, _ = res.LastInsertId()
	u.CreatedAt, u.UpdatedAt = now, now
	return nil
}

func (s *Store) UpdateUps(u *UPS) error {
	normalizeUps(u)
	exists, err := s.upsExists(u.Host, u.Port, u.Protocol, u.NutName, u.ID)
	if err != nil {
		return err
	}
	if exists {
		return ErrConflict
	}
	res, err := s.db.Exec(`UPDATE ups SET name=?, host=?, port=?, protocol=?, nut_name=?, battery_date=?, role=?, master_host=?, enabled=?, updated_at=? WHERE id=?`,
		u.Name, u.Host, u.Port, u.Protocol, u.NutName, nullString(u.BatteryDate), u.Role, nullString(u.MasterHost), boolInt(u.Enabled), nowUnix(), u.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteUps(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM sample WHERE ups_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM sample_agg WHERE ups_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM event WHERE ups_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM alert_rule WHERE ups_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE ups SET parent_id=NULL, link_state=NULL WHERE parent_id=?`, id); err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM ups WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// SetLink 更新主从关联；state 为空时清空关联。
func (s *Store) SetLink(id int64, parentID *int64, state string) error {
	var pid any
	if parentID != nil {
		pid = *parentID
	}
	var st any
	if state != "" {
		st = state
	}
	_, err := s.db.Exec(`UPDATE ups SET parent_id=?, link_state=?, updated_at=? WHERE id=?`, pid, st, nowUnix(), id)
	return err
}

func (s *Store) SetLastSerial(id int64, serial string) error {
	_, err := s.db.Exec(`UPDATE ups SET last_serial=? WHERE id=?`, nullString(serial), id)
	return err
}

func (s *Store) FindMasterByHost(host string) (*UPS, error) {
	row := s.db.QueryRow(`SELECT id, name, host, port, COALESCE(protocol,'apcupsd'), COALESCE(nut_name,'ups'), role, COALESCE(master_host,''), parent_id, link_state, last_serial, COALESCE(battery_date,''), muted_until, COALESCE(mute_reason,''), enabled, created_at, updated_at
		FROM ups WHERE role='master' AND lower(host)=lower(?) ORDER BY id LIMIT 1`, strings.TrimSpace(host))
	return scanUps(row)
}

// SetUpsMute 设置告警静默截止时间与原因；until 为 0 表示取消静默。
func (s *Store) SetUpsMute(id int64, until int64, reason string) error {
	res, err := s.db.Exec(`UPDATE ups SET muted_until=?, mute_reason=?, updated_at=? WHERE id=?`, until, nullString(reason), nowUnix(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func nullString(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
