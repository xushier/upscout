package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xushier/upscout/internal/notifier"
	"github.com/xushier/upscout/internal/store"
)

type runtimeSettings struct {
	interval         time.Duration
	timeout          time.Duration
	failThreshold    int
	batteryLow       float64
	runtimeLow       float64
	batteryAgeMonths int
}

type state struct {
	status         string
	lastKnown      string
	serial         string
	reading        Reading
	values         store.Sample
	lastSuccess    int64
	commFailures   int
	recovery       int
	lastError      string
	outageStart    int64
	successTotal   int64
	failureTotal   int64
	batteryChecked int64
	rules          map[int64]*ruleState
}

// Snapshot 是 API 展示用的运行时快照。
type Snapshot struct {
	Status       string            `json:"status"`
	Online       bool              `json:"online"`
	Hostname     string            `json:"hostname"`
	Model        string            `json:"model"`
	SerialNo     string            `json:"serialno"`
	Firmware     string            `json:"firmware"`
	LineV        *float64          `json:"linev"`
	LoadPct      *float64          `json:"loadpct"`
	BCharge      *float64          `json:"bcharge"`
	TimeLeft     *float64          `json:"timeleft"`
	BattV        *float64          `json:"battv"`
	ITemp        *float64          `json:"itemp"`
	BatteryDate  string            `json:"battery_date"`
	Raw          map[string]string `json:"raw"`
	LastSuccess  int64             `json:"last_success"`
	CommFailures int               `json:"comm_failures"`
	LastError    string            `json:"last_error"`
	SuccessTotal int64             `json:"success_total"`
	FailureTotal int64             `json:"failure_total"`
}

// Manager 负责所有 UPS 的并发采集与状态机。
type Manager struct {
	store    *store.Store
	notifier *notifier.Notifier
	logger   *slog.Logger

	settings atomic.Pointer[runtimeSettings]
	rules    atomic.Pointer[map[int64][]store.AlertRule]

	mu      sync.Mutex
	states  map[int64]*state
	ups     map[int64]store.UPS
	workers map[int64]context.CancelFunc

	baseCtx context.Context
	wg      sync.WaitGroup
}

func New(st *store.Store, nt *notifier.Notifier, logger *slog.Logger) *Manager {
	m := &Manager{
		store:    st,
		notifier: nt,
		logger:   logger,
		states:   make(map[int64]*state),
		ups:      make(map[int64]store.UPS),
		workers:  make(map[int64]context.CancelFunc),
	}
	empty := map[int64][]store.AlertRule{}
	m.rules.Store(&empty)
	return m
}

// ApplySettings 将设置转换为运行时参数（热更新）。
func (m *Manager) ApplySettings(cfg store.Settings) {
	rs := &runtimeSettings{
		interval:         time.Duration(cfg.Interval) * time.Second,
		timeout:          time.Duration(cfg.Timeout) * time.Second,
		failThreshold:    cfg.FailThreshold,
		batteryLow:       cfg.BatteryLow,
		runtimeLow:       cfg.RuntimeLow,
		batteryAgeMonths: cfg.BatteryAge,
	}
	if rs.interval < time.Second {
		rs.interval = 10 * time.Second
	}
	if rs.timeout < time.Second {
		rs.timeout = 3 * time.Second
	}
	if rs.failThreshold < 1 {
		rs.failThreshold = 3
	}
	if rs.batteryAgeMonths < 1 {
		rs.batteryAgeMonths = 36
	}
	m.settings.Store(rs)
}

// Start 启动采集与后台任务。
func (m *Manager) Start(ctx context.Context) {
	m.baseCtx = ctx
	cfg, err := m.store.GetSettings()
	if err != nil {
		m.logger.Error("读取采集设置失败", "error", err)
	}
	m.ApplySettings(cfg)
	m.ReloadRules()
	m.Reload()
	go m.janitor(ctx)
	if _, err := m.store.CreateEvent(nil, "system.started", "info", "UPScout 已启动", "", true); err != nil {
		m.logger.Warn("写入启动事件失败", "error", err)
	}
}

// Reload 重新加载 UPS 列表并重启采集协程。
func (m *Manager) Reload() {
	list, err := m.store.ListUps()
	if err != nil {
		m.logger.Error("读取 UPS 列表失败", "error", err)
		return
	}
	type startItem struct {
		ups store.UPS
		ctx context.Context
	}
	var starts []startItem

	m.mu.Lock()
	baseCtx := m.baseCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	for _, cancel := range m.workers {
		cancel()
	}
	m.workers = make(map[int64]context.CancelFunc)
	m.ups = make(map[int64]store.UPS, len(list))
	for _, u := range list {
		m.ups[u.ID] = u
		st, ok := m.states[u.ID]
		if !ok {
			st = &state{status: "UNKNOWN", serial: u.LastSerial.String}
			m.states[u.ID] = st
		}
		if !u.Enabled {
			continue
		}
		workerCtx, cancel := context.WithCancel(baseCtx)
		m.workers[u.ID] = cancel
		starts = append(starts, startItem{ups: u, ctx: workerCtx})
	}
	m.mu.Unlock()

	for _, item := range starts {
		m.wg.Add(1)
		go func(item startItem) {
			defer m.wg.Done()
			m.runWorker(item.ctx, item.ups)
		}(item)
	}
}

// ApplyMute 更新缓存的告警静默状态，不重启采集协程。
func (m *Manager) ApplyMute(id int64, until int64, reason string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cached, ok := m.ups[id]; ok {
		cached.MutedUntil = until
		cached.MuteReason = reason
		m.ups[id] = cached
	}
}

// ReloadRules 重新加载自定义告警规则（热更新）。
func (m *Manager) ReloadRules() {
	list, err := m.store.ListAlertRules(0)
	if err != nil {
		m.logger.Error("读取告警规则失败", "error", err)
		return
	}
	grouped := make(map[int64][]store.AlertRule)
	for _, rule := range list {
		if !rule.Enabled {
			continue
		}
		grouped[rule.UPSID] = append(grouped[rule.UPSID], rule)
	}
	m.rules.Store(&grouped)
}

// rulesFor 返回指定 UPS 的全部生效规则（含应用于全部 UPS 的规则）。
func (m *Manager) rulesFor(upsID int64) []store.AlertRule {
	p := m.rules.Load()
	if p == nil {
		return nil
	}
	grouped := *p
	own := grouped[upsID]
	global := grouped[0]
	if len(global) == 0 {
		return own
	}
	out := make([]store.AlertRule, 0, len(own)+len(global))
	out = append(out, own...)
	out = append(out, global...)
	return out
}

// Stop 停止所有采集协程。
func (m *Manager) Stop() {
	m.mu.Lock()
	for _, cancel := range m.workers {
		cancel()
	}
	m.workers = make(map[int64]context.CancelFunc)
	m.mu.Unlock()
	m.wg.Wait()
}

func (m *Manager) runWorker(ctx context.Context, u store.UPS) {
	for {
		m.collectOnce(ctx, u)
		rs := m.settings.Load()
		interval := 10 * time.Second
		if rs != nil {
			interval = rs.interval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (m *Manager) collectOnce(ctx context.Context, u store.UPS) {
	rs := m.settings.Load()
	if rs == nil {
		return
	}
	fetchCtx, cancel := context.WithTimeout(ctx, rs.timeout)
	defer cancel()
	var fields map[string]string
	var err error
	if u.Protocol == store.ProtocolNUT {
		fields, err = FetchNUT(fetchCtx, u.Host, u.Port, u.NutName, rs.timeout)
	} else {
		fields, err = FetchNIS(fetchCtx, u.Host, u.Port, rs.timeout)
	}
	if err != nil {
		m.handleFailure(u, err)
		return
	}
	reading := ParseFields(fields)
	m.handleSuccess(u, reading, rs)
}

func (m *Manager) handleSuccess(u store.UPS, r Reading, rs *runtimeSettings) {
	status := ParseStatus(r.StatusRaw, r.BCharge, r.TimeLeft, rs.batteryLow, rs.runtimeLow)
	now := time.Now()

	m.mu.Lock()
	st, ok := m.states[u.ID]
	if !ok {
		st = &state{status: "UNKNOWN", serial: u.LastSerial.String}
		m.states[u.ID] = st
	}
	prevStatus := st.status
	prevLastSuccess := st.lastSuccess
	wasLost := prevStatus == "COMM_LOST"

	// 序列号变更检测（跨重启使用数据库基线）。
	if r.SerialNo != "" && st.serial != "" && !strings.EqualFold(r.SerialNo, st.serial) {
		msg := fmt.Sprintf("节点: %s (%s)\n序列号: %s → %s\n时间: %s",
			u.Name, u.Host, st.serial, r.SerialNo, now.Format("2006-01-02 15:04:05"))
		m.emitLocked(u, "ups.serial.changed", "warning", "UPS 序列号变更", msg, status,
			map[string]any{"old": st.serial, "new": r.SerialNo}, true)
	}
	if r.SerialNo != "" {
		st.serial = r.SerialNo
		if err := m.store.SetLastSerial(u.ID, r.SerialNo); err != nil {
			m.logger.Warn("保存序列号失败", "error", err)
		}
	}

	st.reading = r
	st.values = store.Sample{
		UPSID: u.ID, TS: now.Unix(), Status: status,
		LineV: r.LineV, LoadPct: r.LoadPct, BCharge: r.BCharge, TimeLeft: r.TimeLeft,
		BattV: r.BattV, ITemp: r.ITemp, NumXfers: r.NumXfers, TOnBatt: r.TOnBatt,
	}
	if err := m.store.InsertSample(st.values); err != nil {
		m.logger.Warn("写入采样失败", "ups", u.Name, "error", err)
	}
	st.lastSuccess = now.Unix()
	st.commFailures = 0
	st.lastError = ""
	st.successTotal++
	m.evaluateRulesLocked(u, st, m.rulesFor(u.ID), r, status, now)
	m.checkBatteryHealthLocked(u, st, rs, r, status, now)

	if wasLost {
		st.recovery++
		if st.recovery >= 2 {
			st.status = status
			st.lastKnown = ""
			st.recovery = 0
			last := "从未成功"
			if prevLastSuccess > 0 {
				last = time.Unix(prevLastSuccess, 0).Format("2006-01-02 15:04:05")
			}
			msg := fmt.Sprintf("节点: %s (%s)\n通信已恢复，当前状态: %s\n最后一次成功: %s\n时间: %s",
				u.Name, u.Host, status, last, now.Format("2006-01-02 15:04:05"))
			m.emitLocked(u, "ups.comm.back", "info", "UPS 通信恢复", msg, status, nil, true)
			m.logger.Info("UPS 通信恢复", "ups", u.Name, "host", u.Host)
		}
	} else {
		for _, tr := range StateTransitions(prevStatus, status) {
			m.emitTransitionLocked(u, st, tr.Type, status, now)
		}
		st.status = status
	}
	m.inferLinkLocked(u, st)
	m.mu.Unlock()
}

func (m *Manager) emitTransitionLocked(u store.UPS, st *state, typ, status string, now time.Time) {
	r := st.reading
	base := fmt.Sprintf("节点: %s (%s)\n", u.Name, u.Host)
	tm := now.Format("2006-01-02 15:04:05")
	switch typ {
	case "ups.power.out":
		st.outageStart = now.Unix()
		msg := base + fmt.Sprintf("状态: %s\n电池: %s | 负载: %s | 剩余: %s\n时间: %s",
			status, pct(r.BCharge), pct(r.LoadPct), minutes(r.TimeLeft), tm)
		m.emitLocked(u, typ, "critical", "UPS 断电", msg, status,
			map[string]any{"linev": r.LineV, "loadpct": r.LoadPct, "bcharge": r.BCharge, "timeleft": r.TimeLeft}, true)
	case "ups.power.back":
		duration := "未知"
		if st.outageStart > 0 {
			duration = humanDuration(now.Unix() - st.outageStart)
		}
		st.outageStart = 0
		msg := base + fmt.Sprintf("状态: %s | 电池: %s\n断电时长: %s\n时间: %s", status, pct(r.BCharge), duration, tm)
		m.emitLocked(u, typ, "info", "UPS 供电恢复", msg, status,
			map[string]any{"bcharge": r.BCharge, "duration": duration}, true)
	case "ups.lowbattery":
		msg := base + fmt.Sprintf("状态: %s\n电池: %s | 剩余: %s\n电池电量不足，请及时处理\n时间: %s",
			status, pct(r.BCharge), minutes(r.TimeLeft), tm)
		m.emitLocked(u, typ, "critical", "UPS 电量不足", msg, status,
			map[string]any{"bcharge": r.BCharge, "timeleft": r.TimeLeft}, true)
	case "ups.battery.recovered":
		msg := base + fmt.Sprintf("状态: %s | 电池: %s\n时间: %s", status, pct(r.BCharge), tm)
		m.emitLocked(u, typ, "info", "UPS 电池电量恢复", msg, status,
			map[string]any{"bcharge": r.BCharge}, true)
	}
}

func (m *Manager) handleFailure(u store.UPS, err error) {
	rs := m.settings.Load()
	if rs == nil {
		return
	}
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.states[u.ID]
	if !ok {
		st = &state{status: "UNKNOWN", serial: u.LastSerial.String}
		m.states[u.ID] = st
	}
	st.lastError = err.Error()
	st.recovery = 0
	st.commFailures++
	st.failureTotal++
	if st.status != "COMM_LOST" && st.commFailures >= rs.failThreshold {
		st.lastKnown = st.status
		st.status = "COMM_LOST"
		last := "从未成功"
		if st.lastSuccess > 0 {
			last = time.Unix(st.lastSuccess, 0).Format("2006-01-02 15:04:05")
		}
		msg := fmt.Sprintf("节点: %s (%s)\n连续 %d 次采集失败，最后一次成功于 %s\n错误: %s\n时间: %s",
			u.Name, u.Host, st.commFailures, last, err.Error(), now.Format("2006-01-02 15:04:05"))
		m.emitLocked(u, "ups.comm.lost", "critical", "UPS 通信中断", msg, "COMM_LOST",
			map[string]any{"failures": st.commFailures, "error": err.Error()}, true)
		m.logger.Warn("UPS 通信中断", "ups", u.Name, "host", u.Host, "failures", st.commFailures, "error", err)
	}
}

func (m *Manager) emitLocked(u store.UPS, typ, level, title, message, status string, detail map[string]any, push bool) {
	muted := false
	if push {
		if cached, ok := m.ups[u.ID]; ok && cached.MutedUntil > time.Now().Unix() {
			muted = true
			push = false
		}
	}
	detailJSON := ""
	if len(detail) > 0 {
		if b, err := json.Marshal(detail); err == nil {
			detailJSON = string(b)
		}
	}
	upsID := u.ID
	ev, err := m.store.CreateEvent(&upsID, typ, level, message, detailJSON, !push && !muted)
	if err != nil {
		m.logger.Error("写入事件失败", "error", err)
		return
	}
	if muted {
		m.logger.Info("UPS 处于静默期，已跳过通知", "event", typ, "ups", u.Name)
	}
	m.logger.Info("产生事件", "event", typ, "level", level, "ups", u.Name)
	if !push || m.notifier == nil {
		return
	}
	ne := notifier.Event{
		ID: ev.ID, UPSID: &upsID, UpsName: u.Name, UpsHost: u.Host,
		Type: typ, Level: level, Title: title, Message: message, Status: status, Timestamp: time.Now(),
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		m.notifier.Notify(ctx, ne)
	}()
}

func (m *Manager) inferLinkLocked(u store.UPS, st *state) {
	if u.Role != "slave" || strings.TrimSpace(u.MasterHost) == "" {
		return
	}
	cached, ok := m.ups[u.ID]
	if !ok || (cached.LinkState.Valid && cached.LinkState.String == "confirmed") {
		return
	}
	target := strings.TrimSpace(u.MasterHost)
	var found *store.UPS
	for _, cand := range m.ups {
		if cand.ID == u.ID || cand.Role != "master" {
			continue
		}
		if strings.EqualFold(cand.Host, target) {
			c := cand
			found = &c
			break
		}
		if ms, ok := m.states[cand.ID]; ok && ms.reading.Hostname != "" && strings.EqualFold(ms.reading.Hostname, target) {
			c := cand
			found = &c
			break
		}
	}
	if found == nil {
		if cached.ParentID.Valid || !cached.LinkState.Valid || cached.LinkState.String != "unmatched" {
			if err := m.store.SetLink(u.ID, nil, "unmatched"); err != nil {
				m.logger.Warn("更新主从关系失败", "error", err)
			}
			cached.ParentID.Valid = false
			cached.LinkState.Valid = true
			cached.LinkState.String = "unmatched"
			m.ups[u.ID] = cached
		}
		return
	}
	linkState := "inferred"
	if ms, ok := m.states[found.ID]; ok && st.serial != "" && ms.serial != "" {
		if strings.EqualFold(st.serial, ms.serial) {
			linkState = "inferred_serial"
		} else {
			linkState = "conflict"
		}
	}
	sameParent := cached.ParentID.Valid && cached.ParentID.Int64 == found.ID
	sameState := cached.LinkState.Valid && cached.LinkState.String == linkState
	if !sameParent || !sameState {
		parentID := found.ID
		if err := m.store.SetLink(u.ID, &parentID, linkState); err != nil {
			m.logger.Warn("更新主从关系失败", "error", err)
		}
		cached.ParentID.Valid = true
		cached.ParentID.Int64 = found.ID
		cached.LinkState.Valid = true
		cached.LinkState.String = linkState
		m.ups[u.ID] = cached
	}
}

// Snapshot 返回指定 UPS 的运行时快照。
func (m *Manager) Snapshot(id int64) Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.states[id]
	if !ok {
		return Snapshot{Status: "UNKNOWN"}
	}
	return snapshotOf(st)
}

// Snapshots 返回全部 UPS 的运行时快照。
func (m *Manager) Snapshots() map[int64]Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[int64]Snapshot, len(m.states))
	for id, st := range m.states {
		out[id] = snapshotOf(st)
	}
	return out
}

func snapshotOf(st *state) Snapshot {
	status := st.status
	if status == "" {
		status = "UNKNOWN"
	}
	return Snapshot{
		Status: status, Online: status == "ONLINE",
		Hostname: st.reading.Hostname, Model: st.reading.Model, SerialNo: st.reading.SerialNo, Firmware: st.reading.Firmware,
		LineV: st.reading.LineV, LoadPct: st.reading.LoadPct, BCharge: st.reading.BCharge,
		TimeLeft: st.reading.TimeLeft, BattV: st.reading.BattV, ITemp: st.reading.ITemp,
		BatteryDate: st.reading.BattDate,
		Raw:         st.reading.Raw,
		LastSuccess: st.lastSuccess, CommFailures: st.commFailures, LastError: st.lastError,
		SuccessTotal: st.successTotal, FailureTotal: st.failureTotal,
	}
}

func (m *Manager) janitor(ctx context.Context) {
	now := time.Now().Unix()
	if err := m.store.Aggregate(now-24*3600, now); err != nil {
		m.logger.Warn("启动聚合失败", "error", err)
	}
	m.maybeSendDigest(ctx)
	aggTicker := time.NewTicker(time.Minute)
	cleanTicker := time.NewTicker(time.Hour)
	defer aggTicker.Stop()
	defer cleanTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-aggTicker.C:
			now := time.Now()
			m.maybeSendDigest(ctx)
			if err := m.store.Aggregate(now.Unix()-2*3600, now.Unix()); err != nil {
				m.logger.Warn("聚合采样失败", "error", err)
			}
		case <-cleanTicker.C:
			cfg, err := m.store.GetSettings()
			if err != nil {
				continue
			}
			now := time.Now().Unix()
			if err := m.store.Cleanup(now-int64(cfg.SampleDays)*86400, now-int64(cfg.AggDays)*86400, now-180*86400); err != nil {
				m.logger.Warn("清理过期数据失败", "error", err)
			}
		}
	}
}

// maybeSendDigest 在到达设定时间且当天尚未发送时生成并推送每日巡检摘要。
func (m *Manager) maybeSendDigest(ctx context.Context) {
	cfg, err := m.store.GetSettings()
	if err != nil {
		m.logger.Warn("读取每日摘要设置失败", "error", err)
		return
	}
	if !cfg.DigestEnabled {
		return
	}
	now := time.Now()
	if now.Hour() != cfg.DigestHour {
		return
	}
	today := now.Format("2006-01-02")
	if cfg.DigestLast == today {
		return
	}
	title, body := m.buildDigest(now, cfg.BatteryAge)
	sendCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	sent := false
	if m.notifier != nil {
		sent = m.notifier.SendDigest(sendCtx, title, body)
	}
	if _, err := m.store.CreateEvent(nil, "system.digest", "info", body, "", sent); err != nil {
		m.logger.Warn("写入每日摘要事件失败", "error", err)
	}
	if err := m.store.SaveDigestLast(today); err != nil {
		m.logger.Warn("记录每日摘要发送日期失败", "error", err)
	}
	m.logger.Info("每日巡检摘要已生成", "sent", sent, "title", title)
}

// buildDigest 汇总运行时状态与近 24 小时事件，生成摘要标题与正文。
func (m *Manager) buildDigest(now time.Time, batteryAgeLimit int) (string, string) {
	m.mu.Lock()
	nodes := make([]DigestNode, 0, len(m.ups))
	var activeOutage int64
	for _, u := range m.ups {
		if !u.Enabled {
			continue
		}
		node := DigestNode{
			Name: u.Name, Host: u.Host, Status: "UNKNOWN",
			Muted: u.MutedUntil > now.Unix(),
		}
		if st, ok := m.states[u.ID]; ok {
			if st.status != "" {
				node.Status = st.status
			}
			node.LineV = st.reading.LineV
			node.LoadPct = st.reading.LoadPct
			node.BCharge = st.reading.BCharge
			node.TimeLeft = st.reading.TimeLeft
			node.LastSuccess = st.lastSuccess
			if st.outageStart > 0 && now.Unix() > st.outageStart {
				activeOutage += now.Unix() - st.outageStart
			}
			date := strings.TrimSpace(u.BatteryDate)
			if date == "" {
				date = strings.TrimSpace(st.reading.BattDate)
			}
			if months, ok := BatteryAgeMonths(date, now); ok {
				node.BatteryAgeMonths = months
			}
		}
		nodes = append(nodes, node)
	}
	m.mu.Unlock()

	stats := DigestStats{BatteryAgeLimit: batteryAgeLimit}
	raw, err := m.store.DigestStats(now.Unix() - 24*3600)
	if err != nil {
		m.logger.Warn("统计每日摘要事件失败", "error", err)
	} else {
		stats.Events = raw.Events
		stats.Critical = raw.Critical
		stats.Warning = raw.Warning
		stats.Outages = raw.Outages
		stats.OutageSeconds = raw.OutageSeconds
	}
	stats.OutageSeconds += activeOutage
	return BuildDigest(nodes, stats, now)
}

func pct(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", *v)
}

func minutes(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.0f 分钟", *v)
}

func humanDuration(seconds int64) string {
	if seconds < 0 {
		seconds = 0
	}
	h := seconds / 3600
	m := (seconds % 3600) / 60
	s := seconds % 60
	if h > 0 {
		return fmt.Sprintf("%d 时 %d 分 %d 秒", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%d 分 %d 秒", m, s)
	}
	return fmt.Sprintf("%d 秒", s)
}
