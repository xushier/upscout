package api

import (
	"encoding/json"
	"net/http"
)

var themes = map[string]bool{"blue": true, "cyan": true, "emerald": true, "violet": true, "orange": true, "rose": true}
var modes = map[string]bool{"light": true, "dark": true, "system": true}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	cfg, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "读取设置失败")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var patch map[string]json.RawMessage
	if err := readJSON(r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	cfg, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "读取设置失败")
		return
	}
	for key, raw := range patch {
		switch key {
		case "appearance.mode":
			var v string
			if err := json.Unmarshal(raw, &v); err != nil || !modes[v] {
				writeError(w, http.StatusBadRequest, "invalid_config", "appearance.mode 必须是 light/dark/system")
				return
			}
			cfg.Mode = v
		case "appearance.theme":
			var v string
			if err := json.Unmarshal(raw, &v); err != nil || !themes[v] {
				writeError(w, http.StatusBadRequest, "invalid_config", "appearance.theme 不受支持")
				return
			}
			cfg.Theme = v
		case "collect.interval", "collect.timeout", "collect.fail_threshold", "retain.sample_days", "retain.agg_days", "alert.battery_age_months":
			var v int
			if err := json.Unmarshal(raw, &v); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_config", "数值字段格式错误")
				return
			}
			switch key {
			case "collect.interval":
				if v < 5 || v > 3600 {
					writeError(w, http.StatusBadRequest, "invalid_config", "采集间隔需在 5-3600 秒之间")
					return
				}
				cfg.Interval = v
			case "collect.timeout":
				if v < 1 || v > 30 {
					writeError(w, http.StatusBadRequest, "invalid_config", "采集超时需在 1-30 秒之间")
					return
				}
				cfg.Timeout = v
			case "collect.fail_threshold":
				if v < 1 || v > 10 {
					writeError(w, http.StatusBadRequest, "invalid_config", "失败阈值需在 1-10 次之间")
					return
				}
				cfg.FailThreshold = v
			case "retain.sample_days":
				if v < 1 || v > 3650 {
					writeError(w, http.StatusBadRequest, "invalid_config", "原始数据保留需在 1-3650 天之间")
					return
				}
				cfg.SampleDays = v
			case "retain.agg_days":
				if v < 1 || v > 3650 {
					writeError(w, http.StatusBadRequest, "invalid_config", "聚合数据保留需在 1-3650 天之间")
					return
				}
				cfg.AggDays = v
			case "alert.battery_age_months":
				if v < 1 || v > 240 {
					writeError(w, http.StatusBadRequest, "invalid_config", "电池提醒月龄需在 1-240 月之间")
					return
				}
				cfg.BatteryAge = v
			}
		case "notify.digest_enabled":
			var v bool
			if err := json.Unmarshal(raw, &v); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_config", "每日摘要开关格式错误")
				return
			}
			cfg.DigestEnabled = v
		case "notify.digest_hour":
			var v int
			if err := json.Unmarshal(raw, &v); err != nil || v < 0 || v > 23 {
				writeError(w, http.StatusBadRequest, "invalid_config", "每日摘要发送时间需在 0-23 点之间")
				return
			}
			cfg.DigestHour = v
		case "alert.battery_low", "alert.runtime_low":
			var v float64
			if err := json.Unmarshal(raw, &v); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_config", "阈值格式错误")
				return
			}
			if key == "alert.battery_low" {
				if v < 0 || v > 100 {
					writeError(w, http.StatusBadRequest, "invalid_config", "低电量阈值需在 0-100% 之间")
					return
				}
				cfg.BatteryLow = v
			} else {
				if v < 0 || v > 600 {
					writeError(w, http.StatusBadRequest, "invalid_config", "剩余时间阈值需在 0-600 分钟之间")
					return
				}
				cfg.RuntimeLow = v
			}
		default:
			writeError(w, http.StatusBadRequest, "invalid_config", "未知设置项: "+key)
			return
		}
	}
	if err := s.store.SaveSettings(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "保存设置失败")
		return
	}
	s.manager.ApplySettings(cfg)
	writeJSON(w, http.StatusOK, cfg)
}
