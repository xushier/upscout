package collector

import (
	"fmt"
	"strings"
	"time"

	"github.com/xushier/upscout/internal/store"
)

// 事件类型：自定义规则触发/恢复与电池健康提醒。
const (
	eventAlertRule      = "alert.rule"
	eventAlertRuleClear = "alert.rule.clear"
	eventBatteryHealth  = "ups.battery.health"
)

type ruleState struct {
	since int64
	fired bool
}

var alertMetricLabels = map[string]string{
	"load":     "负载",
	"itemp":    "温度",
	"linev":    "输入电压",
	"timeleft": "剩余续航",
	"bcharge":  "电池电量",
}

func alertMetricValue(r Reading, metric string) *float64 {
	switch metric {
	case "load":
		return r.LoadPct
	case "itemp":
		return r.ITemp
	case "linev":
		return r.LineV
	case "timeleft":
		return r.TimeLeft
	case "bcharge":
		return r.BCharge
	}
	return nil
}

func ruleMatches(rule store.AlertRule, value float64) bool {
	if rule.Op == "lt" {
		return value < rule.Threshold
	}
	return value > rule.Threshold
}

func formatAlertMetric(metric string, value float64) string {
	switch metric {
	case "load", "bcharge":
		return fmt.Sprintf("%.0f%%", value)
	case "itemp":
		return fmt.Sprintf("%.1f °C", value)
	case "linev":
		return fmt.Sprintf("%.1f V", value)
	case "timeleft":
		return fmt.Sprintf("%.0f 分钟", value)
	}
	return fmt.Sprintf("%.1f", value)
}

func alertRuleCondition(rule store.AlertRule) string {
	label := alertMetricLabels[rule.Metric]
	if label == "" {
		label = rule.Metric
	}
	op := "高于"
	if rule.Op == "lt" {
		op = "低于"
	}
	return fmt.Sprintf("%s %s %s", label, op, formatAlertMetric(rule.Metric, rule.Threshold))
}

// evaluateRulesLocked 在每次成功采集后评估自定义规则；调用方需持有 m.mu。
func (m *Manager) evaluateRulesLocked(u store.UPS, st *state, rules []store.AlertRule, r Reading, status string, now time.Time) {
	if st.rules == nil {
		st.rules = make(map[int64]*ruleState)
	}
	active := make(map[int64]bool, len(rules))
	for _, rule := range rules {
		active[rule.ID] = true
		if !rule.Enabled {
			continue
		}
		value := alertMetricValue(r, rule.Metric)
		if value == nil {
			continue
		}
		rs := st.rules[rule.ID]
		if rs == nil {
			rs = &ruleState{}
			st.rules[rule.ID] = rs
		}
		if ruleMatches(rule, *value) {
			if rs.since == 0 {
				rs.since = now.Unix()
			}
			if rs.fired || now.Unix()-rs.since < int64(rule.Duration) {
				continue
			}
			rs.fired = true
			msg := fmt.Sprintf("节点: %s (%s)\n规则: %s\n当前值: %s\n持续时间: %s\n时间: %s",
				u.Name, u.Host, alertRuleCondition(rule), formatAlertMetric(rule.Metric, *value),
				durationText(rule.Duration), now.Format("2006-01-02 15:04:05"))
			m.emitLocked(u, eventAlertRule, rule.Level, "自定义告警触发", msg, status,
				map[string]any{
					"rule_id": rule.ID, "metric": rule.Metric, "op": rule.Op,
					"threshold": rule.Threshold, "value": *value, "duration": rule.Duration,
				}, true)
			continue
		}
		if rs.fired {
			msg := fmt.Sprintf("节点: %s (%s)\n规则: %s\n当前值: %s\n指标已恢复到阈值以内\n时间: %s",
				u.Name, u.Host, alertRuleCondition(rule), formatAlertMetric(rule.Metric, *value),
				now.Format("2006-01-02 15:04:05"))
			m.emitLocked(u, eventAlertRuleClear, "info", "自定义告警恢复", msg, status,
				map[string]any{"rule_id": rule.ID, "metric": rule.Metric, "value": *value}, true)
		}
		rs.since = 0
		rs.fired = false
	}
	for id := range st.rules {
		if !active[id] {
			delete(st.rules, id)
		}
	}
}

func durationText(seconds int) string {
	if seconds <= 0 {
		return "立即触发"
	}
	return humanDuration(int64(seconds))
}

// checkBatteryHealthLocked 每小时最多检查一次电池月龄，提醒事件 7 天内不重复。
func (m *Manager) checkBatteryHealthLocked(u store.UPS, st *state, rs *runtimeSettings, r Reading, status string, now time.Time) {
	if rs.batteryAgeMonths <= 0 {
		return
	}
	if st.batteryChecked > 0 && now.Unix()-st.batteryChecked < 3600 {
		return
	}
	st.batteryChecked = now.Unix()

	date := strings.TrimSpace(u.BatteryDate)
	if date == "" {
		date = strings.TrimSpace(r.BattDate)
	}
	months, ok := BatteryAgeMonths(date, now)
	if !ok || months < rs.batteryAgeMonths {
		return
	}
	recent, err := m.store.HasEventSince(u.ID, eventBatteryHealth, now.Unix()-7*86400)
	if err != nil {
		m.logger.Warn("检查电池提醒事件失败", "ups", u.Name, "error", err)
		return
	}
	if recent {
		return
	}
	msg := fmt.Sprintf("节点: %s (%s)\n电池安装日期: %s\n已使用: %d 个月（提醒阈值 %d 个月）\n电池容量与续航可能已明显下降，建议安排更换并做一次断电自检。\n时间: %s",
		u.Name, u.Host, date, months, rs.batteryAgeMonths, now.Format("2006-01-02 15:04:05"))
	m.emitLocked(u, eventBatteryHealth, "warning", "电池健康提醒", msg, status,
		map[string]any{"battery_date": date, "age_months": months, "threshold_months": rs.batteryAgeMonths}, true)
}
