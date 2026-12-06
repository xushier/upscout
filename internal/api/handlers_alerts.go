package api

import (
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/xushier/upscout/internal/store"
)

type alertRuleRequest struct {
	UPSID     int64   `json:"ups_id"`
	Metric    string  `json:"metric"`
	Op        string  `json:"op"`
	Threshold float64 `json:"threshold"`
	Duration  int     `json:"duration"`
	Level     string  `json:"level"`
	Enabled   *bool   `json:"enabled"`
}

var alertMetrics = map[string]bool{
	"load": true, "itemp": true, "linev": true, "timeleft": true, "bcharge": true,
}

func normalizeAlertRuleRequest(req *alertRuleRequest) error {
	req.Metric = strings.ToLower(strings.TrimSpace(req.Metric))
	req.Op = strings.ToLower(strings.TrimSpace(req.Op))
	req.Level = strings.ToLower(strings.TrimSpace(req.Level))
	if req.Level == "" {
		req.Level = "warning"
	}
	if !alertMetrics[req.Metric] {
		return fmt.Errorf("指标仅支持 load、itemp、linev、timeleft、bcharge")
	}
	if req.Op != "gt" && req.Op != "lt" {
		return fmt.Errorf("比较方式仅支持 gt（高于）或 lt（低于）")
	}
	if req.Level != "warning" && req.Level != "critical" {
		return fmt.Errorf("级别仅支持 warning 或 critical")
	}
	if math.IsNaN(req.Threshold) || math.IsInf(req.Threshold, 0) {
		return fmt.Errorf("阈值必须是有效数字")
	}
	switch req.Metric {
	case "load", "bcharge":
		if req.Threshold < 0 || req.Threshold > 100 {
			return fmt.Errorf("百分比阈值需在 0-100 之间")
		}
	case "itemp":
		if req.Threshold < -40 || req.Threshold > 150 {
			return fmt.Errorf("温度阈值需在 -40 到 150 °C 之间")
		}
	case "linev":
		if req.Threshold < 0 || req.Threshold > 600 {
			return fmt.Errorf("电压阈值需在 0-600 V 之间")
		}
	case "timeleft":
		if req.Threshold < 0 || req.Threshold > 1440 {
			return fmt.Errorf("续航阈值需在 0-1440 分钟之间")
		}
	}
	if req.Duration < 0 || req.Duration > 86400 {
		return fmt.Errorf("持续时间需在 0-86400 秒之间")
	}
	if req.UPSID < 0 {
		return fmt.Errorf("UPS ID 不合法")
	}
	return nil
}

func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	upsID := parseIntDefault(q.Get("ups_id"), 0)
	list, err := s.store.ListAlertRules(upsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "读取告警规则失败")
		return
	}
	if q.Get("scope") == "global" {
		global := make([]store.AlertRule, 0, len(list))
		for _, rule := range list {
			if rule.UPSID == 0 {
				global = append(global, rule)
			}
		}
		list = global
	}
	if list == nil {
		list = []store.AlertRule{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateAlert(w http.ResponseWriter, r *http.Request) {
	var req alertRuleRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	if err := normalizeAlertRuleRequest(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	if req.UPSID > 0 {
		if _, err := s.store.GetUps(req.UPSID); err != nil {
			if !mapStoreError(w, err) {
				writeError(w, http.StatusInternalServerError, "internal", "读取 UPS 失败")
			}
			return
		}
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	rule := &store.AlertRule{
		UPSID: req.UPSID, Metric: req.Metric, Op: req.Op, Threshold: req.Threshold,
		Duration: req.Duration, Level: req.Level, Enabled: enabled,
	}
	if err := s.store.CreateAlertRule(rule); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "保存告警规则失败")
		return
	}
	s.manager.ReloadRules()
	writeJSON(w, http.StatusCreated, rule)
}

func (s *Server) handleUpdateAlert(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	old, err := s.store.GetAlertRule(id)
	if err != nil {
		if !mapStoreError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal", "读取告警规则失败")
		}
		return
	}
	var req alertRuleRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	req.UPSID = old.UPSID
	if err := normalizeAlertRuleRequest(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	rule := *old
	rule.Metric, rule.Op, rule.Threshold = req.Metric, req.Op, req.Threshold
	rule.Duration, rule.Level = req.Duration, req.Level
	if req.Enabled != nil {
		rule.Enabled = *req.Enabled
	}
	if err := s.store.UpdateAlertRule(&rule); err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "保存告警规则失败")
		return
	}
	s.manager.ReloadRules()
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) handleDeleteAlert(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	if err := s.store.DeleteAlertRule(id); err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "删除告警规则失败")
		return
	}
	s.manager.ReloadRules()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
