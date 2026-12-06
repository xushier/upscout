package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Store 封装 SQLite 数据访问。
type Store struct {
	db *sql.DB
}

// Open 打开（必要时创建）数据库并执行迁移。
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	path := filepath.Join(dataDir, "upscout.db")
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// 单写连接，避免 SQLite 写锁竞争。
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(time.Hour)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	migrations := []string{migrationV1, migrationV2, migrationV3, migrationV4}
	for i := version; i < len(migrations); i++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("执行迁移 v%d 失败: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

const migrationV1 = `
CREATE TABLE IF NOT EXISTS ups (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL,
    host         TEXT    NOT NULL,
    port         INTEGER NOT NULL DEFAULT 3551,
    role         TEXT    NOT NULL DEFAULT 'master',
    master_host  TEXT,
    parent_id    INTEGER,
    link_state   TEXT,
    last_serial  TEXT,
    enabled      INTEGER NOT NULL DEFAULT 1,
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL,
    UNIQUE(host, port)
);

CREATE TABLE IF NOT EXISTS sample (
    ups_id    INTEGER NOT NULL,
    ts        INTEGER NOT NULL,
    status    TEXT    NOT NULL,
    linev     REAL,
    loadpct   REAL,
    bcharge   REAL,
    timeleft  REAL,
    battv     REAL,
    itemp     REAL,
    numxfers  INTEGER,
    tonbatt   INTEGER,
    PRIMARY KEY (ups_id, ts)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_sample_ts ON sample(ts);

CREATE TABLE IF NOT EXISTS sample_agg (
    ups_id    INTEGER NOT NULL,
    bucket    INTEGER NOT NULL,
    linev_avg REAL, loadpct_avg REAL, bcharge_avg REAL, timeleft_avg REAL,
    battv_avg REAL, itemp_avg REAL,
    status    TEXT,
    PRIMARY KEY (ups_id, bucket)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS event (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    ups_id    INTEGER,
    type      TEXT    NOT NULL,
    level     TEXT    NOT NULL,
    message   TEXT    NOT NULL,
    detail    TEXT,
    created_at INTEGER NOT NULL,
    notified  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_event_time ON event(created_at DESC);

CREATE TABLE IF NOT EXISTS channel (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL,
    type       TEXT    NOT NULL,
    config     TEXT    NOT NULL,
    enabled    INTEGER NOT NULL DEFAULT 1,
    min_level  TEXT    NOT NULL DEFAULT 'info',
    cooldown   INTEGER NOT NULL DEFAULT 300,
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS setting (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS api_token (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL,
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER
);
CREATE INDEX IF NOT EXISTS idx_token_hash ON api_token(token_hash);

CREATE TABLE IF NOT EXISTS session (
    id         TEXT PRIMARY KEY,
    token_hash TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_session_token ON session(token_hash);

CREATE TABLE IF NOT EXISTS admin_user (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    username      TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    updated_at    INTEGER NOT NULL
);

INSERT OR IGNORE INTO setting(key, value) VALUES
    ('appearance.mode', 'system'),
    ('appearance.theme', 'blue'),
    ('collect.interval', '10'),
    ('collect.timeout', '3'),
    ('collect.fail_threshold', '3'),
    ('alert.battery_low', '20'),
    ('alert.runtime_low', '5'),
    ('retain.sample_days', '7'),
    ('retain.agg_days', '365');
`

// migrationV2 增加采集协议与 NUT UPS 名称；同一 NUT 服务器可挂多台 UPS。
const migrationV2 = `
CREATE TABLE ups_v2 (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL,
    host         TEXT    NOT NULL,
    port         INTEGER NOT NULL DEFAULT 3551,
    protocol     TEXT    NOT NULL DEFAULT 'apcupsd',
    nut_name     TEXT    NOT NULL DEFAULT 'ups',
    role         TEXT    NOT NULL DEFAULT 'master',
    master_host  TEXT,
    parent_id    INTEGER,
    link_state   TEXT,
    last_serial  TEXT,
    enabled      INTEGER NOT NULL DEFAULT 1,
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL,
    UNIQUE(host, port, protocol, nut_name)
);

INSERT INTO ups_v2(id, name, host, port, protocol, nut_name, role, master_host, parent_id, link_state, last_serial, enabled, created_at, updated_at)
    SELECT id, name, host, port, 'apcupsd', 'ups', role, master_host, parent_id, link_state, last_serial, enabled, created_at, updated_at FROM ups;

DROP TABLE ups;
ALTER TABLE ups_v2 RENAME TO ups;
`

// migrationV3 增加电池安装日期与自定义告警规则。
const migrationV3 = `
ALTER TABLE ups ADD COLUMN battery_date TEXT;

CREATE TABLE IF NOT EXISTS alert_rule (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    ups_id     INTEGER NOT NULL DEFAULT 0,
    metric     TEXT    NOT NULL,
    op         TEXT    NOT NULL,
    threshold  REAL    NOT NULL,
    duration   INTEGER NOT NULL DEFAULT 0,
    level      TEXT    NOT NULL DEFAULT 'warning',
    enabled    INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_alert_rule_ups ON alert_rule(ups_id);
CREATE INDEX IF NOT EXISTS idx_event_ups_type_time ON event(ups_id, type, created_at);
`

// migrationV4 增加告警静默（维护窗口）字段。
const migrationV4 = `
ALTER TABLE ups ADD COLUMN muted_until INTEGER NOT NULL DEFAULT 0;
ALTER TABLE ups ADD COLUMN mute_reason TEXT;
`
