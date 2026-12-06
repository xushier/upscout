package store

import (
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestDefaultsAndUps(t *testing.T) {
	st := openTestStore(t)
	cfg, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Interval != 10 || cfg.BatteryLow != 20 || cfg.Mode != "system" {
		t.Fatalf("默认设置不正确: %+v", cfg)
	}
	u := &UPS{Name: "pve", Host: "10.0.0.1", Port: 3551, Role: "master", Enabled: true}
	if err := st.CreateUps(u); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateUps(&UPS{Name: "dup", Host: "10.0.0.1", Port: 3551, Role: "master", Enabled: true}); err != ErrConflict {
		t.Fatalf("重复 host:port 应返回冲突, got %v", err)
	}
	list, err := st.ListUps()
	if err != nil || len(list) != 1 {
		t.Fatalf("ListUps = %v, %v", list, err)
	}
	if err := st.SetLastSerial(u.ID, "SN1"); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetUps(u.ID)
	if err != nil || !got.LastSerial.Valid || got.LastSerial.String != "SN1" {
		t.Fatalf("LastSerial 未保存: %+v, %v", got, err)
	}
}

func TestUpsProtocolAndNutNames(t *testing.T) {
	st := openTestStore(t)
	u1 := &UPS{Name: "nut1", Host: "10.0.0.9", Port: 3493, Protocol: ProtocolNUT, NutName: "ups1", Role: "master", Enabled: true}
	if err := st.CreateUps(u1); err != nil {
		t.Fatal(err)
	}
	if u1.Protocol != ProtocolNUT || u1.NutName != "ups1" {
		t.Fatalf("协议字段未保存: %+v", u1)
	}
	u2 := &UPS{Name: "nut2", Host: "10.0.0.9", Port: 3493, Protocol: ProtocolNUT, NutName: "ups2", Role: "master", Enabled: true}
	if err := st.CreateUps(u2); err != nil {
		t.Fatalf("同一 NUT 服务器不同 UPS 名称应允许: %v", err)
	}
	dup := &UPS{Name: "dup", Host: "10.0.0.9", Port: 3493, Protocol: ProtocolNUT, NutName: "ups1", Role: "master", Enabled: true}
	if err := st.CreateUps(dup); err != ErrConflict {
		t.Fatalf("重复 NUT 端点应返回冲突, got %v", err)
	}
	got, err := st.GetUps(u1.ID)
	if err != nil || got.Protocol != ProtocolNUT || got.NutName != "ups1" {
		t.Fatalf("GetUps = %+v, %v", got, err)
	}
	if err := st.UpdateUps(&UPS{ID: u2.ID, Name: "nut2", Host: "10.0.0.9", Port: 3493, Protocol: ProtocolNUT, NutName: "ups1", Role: "master", Enabled: true}); err != ErrConflict {
		t.Fatalf("更新为重复 NUT 端点应冲突, got %v", err)
	}
}

func TestSamplesAndAggregate(t *testing.T) {
	st := openTestStore(t)
	u := &UPS{Name: "pve", Host: "10.0.0.2", Port: 3551, Role: "master", Enabled: true}
	if err := st.CreateUps(u); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Unix()
	base = base - base%300
	f := func(v float64) *float64 { return &v }
	for i := int64(0); i < 6; i++ {
		sm := Sample{UPSID: u.ID, TS: base + i*10, Status: "ONLINE", LineV: f(230), LoadPct: f(20), BCharge: f(100), TimeLeft: f(30)}
		if err := st.InsertSample(sm); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := st.QueryRaw(u.ID, base, base+60)
	if err != nil || len(raw) != 6 {
		t.Fatalf("QueryRaw = %d, %v", len(raw), err)
	}
	if err := st.Aggregate(base, base+300); err != nil {
		t.Fatal(err)
	}
	agg, err := st.QueryAgg(u.ID, base, base+300, 300)
	if err != nil || len(agg) != 1 {
		t.Fatalf("QueryAgg = %d, %v", len(agg), err)
	}
	if agg[0].LineV == nil || *agg[0].LineV != 230 {
		t.Fatalf("聚合均值不正确: %+v", agg[0])
	}
}

func TestEvents(t *testing.T) {
	st := openTestStore(t)
	uid := int64(1)
	if _, err := st.CreateEvent(&uid, "ups.power.out", "critical", "断电", "{}", true); err != nil {
		t.Fatal(err)
	}
	events, hasMore, err := st.ListEvents(10, 0, "", 0)
	if err != nil || hasMore || len(events) != 1 {
		t.Fatalf("ListEvents = %d,%v,%v", len(events), hasMore, err)
	}
	counts, err := st.CountEventsByTypeLevel()
	if err != nil || counts[[2]string{"ups.power.out", "critical"}] != 1 {
		t.Fatalf("CountEventsByTypeLevel = %v, %v", counts, err)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	st := openTestStore(t)
	cfg, _ := st.GetSettings()
	cfg.Interval = 15
	cfg.BatteryLow = 25
	cfg.Theme = "emerald"
	cfg.BatteryAge = 48
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.Interval != 15 || got.BatteryLow != 25 || got.Theme != "emerald" || got.BatteryAge != 48 {
		t.Fatalf("设置未保存: %+v", got)
	}
	cfg.DigestEnabled = true
	cfg.DigestHour = 7
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveDigestLast("2026-12-06"); err != nil {
		t.Fatal(err)
	}
	got, err = st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !got.DigestEnabled || got.DigestHour != 7 || got.DigestLast != "2026-12-06" {
		t.Fatalf("每日摘要设置未保存: %+v", got)
	}
}

func TestListEventsForExport(t *testing.T) {
	st := openTestStore(t)
	now := time.Now().Unix()
	insert := func(upsID int64, typ, level string, at int64) {
		t.Helper()
		if _, err := st.db.Exec(`INSERT INTO event(ups_id, type, level, message, created_at, notified) VALUES(?,?,?,?,?,0)`,
			upsID, typ, level, typ, at); err != nil {
			t.Fatal(err)
		}
	}
	insert(1, "ups.power.out", "critical", now-30)
	insert(1, "alert.rule", "warning", now-20)
	insert(2, "ups.lowbattery", "critical", now-10)

	events, err := st.ListEventsForExport(now-25, 0, "", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Type != "ups.lowbattery" || events[1].Type != "alert.rule" {
		t.Fatalf("ListEventsForExport() = %+v", events)
	}

	filtered, err := st.ListEventsForExport(0, 0, "critical", 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 1 || filtered[0].Type != "ups.power.out" {
		t.Fatalf("按级别与 UPS 过滤失败: %+v", filtered)
	}
}

func TestDigestStats(t *testing.T) {
	st := openTestStore(t)
	now := time.Now().Unix()
	insert := func(upsID int64, typ, level string, at int64) {
		t.Helper()
		if _, err := st.db.Exec(`INSERT INTO event(ups_id, type, level, message, created_at, notified) VALUES(?,?,?,?,?,0)`,
			upsID, typ, level, typ, at); err != nil {
			t.Fatal(err)
		}
	}
	insert(1, "ups.power.out", "critical", now-200)
	insert(1, "ups.power.back", "info", now-140)
	insert(1, "ups.lowbattery", "critical", now-100)
	insert(2, "ups.power.out", "critical", now-50)
	insert(2, "alert.rule", "warning", now-10)

	got, err := st.DigestStats(now - 300)
	if err != nil {
		t.Fatal(err)
	}
	if got.Events != 5 || got.Critical != 3 || got.Warning != 1 || got.Outages != 2 || got.OutageSeconds != 60 {
		t.Fatalf("DigestStats = %+v", got)
	}
}

func TestAlertRulesAndBatteryDate(t *testing.T) {
	st := openTestStore(t)
	u := &UPS{Name: "pve", Host: "10.0.0.3", Port: 3551, Role: "master", BatteryDate: "2023-05-01", Enabled: true}
	if err := st.CreateUps(u); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetUps(u.ID)
	if err != nil || got.BatteryDate != "2023-05-01" {
		t.Fatalf("电池日期未保存: %+v, %v", got, err)
	}
	rule := &AlertRule{UPSID: u.ID, Metric: "load", Op: "gt", Threshold: 80, Duration: 60, Level: "warning", Enabled: true}
	if err := st.CreateAlertRule(rule); err != nil {
		t.Fatal(err)
	}
	list, err := st.ListAlertRules(u.ID)
	if err != nil || len(list) != 1 || list[0].Metric != "load" || !list[0].Enabled {
		t.Fatalf("ListAlertRules = %+v, %v", list, err)
	}
	rule.Threshold = 90
	if err := st.UpdateAlertRule(rule); err != nil {
		t.Fatal(err)
	}
	updated, err := st.GetAlertRule(rule.ID)
	if err != nil || updated.Threshold != 90 {
		t.Fatalf("规则更新失败: %+v, %v", updated, err)
	}
	if ok, err := st.HasEventSince(u.ID, "alert.rule", 0); err != nil || ok {
		t.Fatalf("HasEventSince 应为 false: %v, %v", ok, err)
	}
	if _, err := st.CreateEvent(&u.ID, "alert.rule", "warning", "触发", "", true); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.HasEventSince(u.ID, "alert.rule", 0); err != nil || !ok {
		t.Fatalf("HasEventSince 应为 true: %v, %v", ok, err)
	}
	if err := st.DeleteUps(u.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := st.ListAlertRules(u.ID); err != nil || len(list) != 0 {
		t.Fatalf("删除 UPS 后规则应被清理: %+v, %v", list, err)
	}
}

func TestUpsMute(t *testing.T) {
	st := openTestStore(t)
	u := &UPS{Name: "pve", Host: "10.0.0.4", Port: 3551, Role: "master", Enabled: true}
	if err := st.CreateUps(u); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Hour).Unix()
	if err := st.SetUpsMute(u.ID, until, "维护窗口"); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetUps(u.ID)
	if err != nil || got.MutedUntil != until || got.MuteReason != "维护窗口" {
		t.Fatalf("静默设置未保存: %+v, %v", got, err)
	}
	list, err := st.ListUps()
	if err != nil || len(list) != 1 || list[0].MutedUntil != until || list[0].MuteReason != "维护窗口" {
		t.Fatalf("ListUps 未返回静默字段: %+v, %v", list, err)
	}
	if err := st.SetUpsMute(u.ID, 0, ""); err != nil {
		t.Fatal(err)
	}
	got, err = st.GetUps(u.ID)
	if err != nil || got.MutedUntil != 0 || got.MuteReason != "" {
		t.Fatalf("取消静默失败: %+v, %v", got, err)
	}
	if err := st.SetUpsMute(9999, until, "x"); err != ErrNotFound {
		t.Fatalf("不存在的 UPS 应返回 ErrNotFound, got %v", err)
	}
}
