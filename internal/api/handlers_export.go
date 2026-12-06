package api

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

var exportEventTitles = map[string]string{
	"ups.power.out":         "UPS 断电",
	"ups.power.back":        "UPS 供电恢复",
	"ups.lowbattery":        "UPS 电量不足",
	"ups.battery.recovered": "UPS 电池电量恢复",
	"ups.comm.lost":         "UPS 通信中断",
	"ups.comm.back":         "UPS 通信恢复",
	"ups.serial.changed":    "UPS 序列号变更",
	"ups.battery.health":    "电池健康提醒",
	"alert.rule":            "自定义告警触发",
	"alert.rule.clear":      "自定义告警恢复",
	"system.started":        "UPScout 已启动",
	"system.digest":         "每日巡检摘要",
}

var exportLevels = map[string]string{
	"critical": "严重",
	"warning":  "警告",
	"info":     "信息",
}

// csvSafe 防止表格软件将用户可控字段当作公式执行。
func csvSafe(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

// handleExportEvents 将符合筛选条件的事件导出为 CSV。
func (s *Server) handleExportEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from := parseIntDefault(q.Get("from"), 0)
	to := parseIntDefault(q.Get("to"), 0)
	upsID := parseIntDefault(q.Get("ups_id"), 0)
	level := q.Get("level")
	if level != "" && level != "info" && level != "warning" && level != "critical" {
		writeError(w, http.StatusBadRequest, "invalid_level", "level 仅支持 info / warning / critical")
		return
	}
	if from > 0 && to > 0 && to < from {
		writeError(w, http.StatusBadRequest, "invalid_range", "结束时间不能早于开始时间")
		return
	}
	events, err := s.store.ListEventsForExport(from, to, level, upsID, 100000)
	if err != nil {
		s.logger.Error("导出事件失败", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "读取事件失败")
		return
	}
	upsList, _ := s.store.ListUps()
	names := map[int64]string{}
	hosts := map[int64]string{}
	for _, u := range upsList {
		names[u.ID] = u.Name
		hosts[u.ID] = u.Host
	}

	filename := fmt.Sprintf("upscout-events-%s.csv", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})

	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	_ = cw.Write([]string{"时间", "节点", "主机", "事件", "类型代码", "级别", "已通知", "消息"})
	for _, e := range events {
		title := exportEventTitles[e.Type]
		if title == "" {
			title = e.Type
		}
		levelLabel := exportLevels[e.Level]
		if levelLabel == "" {
			levelLabel = e.Level
		}
		upsName, upsHost := "", ""
		if e.UPSID != nil {
			upsName = names[*e.UPSID]
			upsHost = hosts[*e.UPSID]
		}
		notified := "否"
		if e.Notified {
			notified = "是"
		}
		_ = cw.Write([]string{
			time.Unix(e.CreatedAt, 0).Format("2006-01-02 15:04:05"),
			csvSafe(upsName), csvSafe(upsHost), title, e.Type, levelLabel, notified, csvSafe(e.Message),
		})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		s.logger.Warn("写入事件 CSV 失败", "error", err)
	}
}

func csvFloat(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', 1, 64)
}

func csvInt(v *int64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatInt(*v, 10)
}

// handleExportSamples 将指定 UPS 在时间范围内的历史采样导出为 CSV。
func (s *Server) handleExportSamples(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	if _, err := s.store.GetUps(id); err != nil {
		if !mapStoreError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal", "读取 UPS 失败")
		}
		return
	}
	items, _, err := s.querySamples(id, r.URL.Query())
	if err != nil {
		var qe *sampleQueryError
		if errors.As(err, &qe) {
			writeError(w, qe.status, qe.code, qe.message)
			return
		}
		s.logger.Error("导出采样失败", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "查询历史数据失败")
		return
	}

	filename := fmt.Sprintf("upscout-samples-%d-%s.csv", id, time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})

	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	_ = cw.Write([]string{"时间", "状态", "输入电压(V)", "负载(%)", "电池电量(%)", "剩余时间(min)", "电池电压(V)", "温度(°C)", "传输次数", "电池供电时长(s)"})
	for _, sm := range items {
		_ = cw.Write([]string{
			time.Unix(sm.TS, 0).Format("2006-01-02 15:04:05"),
			csvSafe(sm.Status),
			csvFloat(sm.LineV), csvFloat(sm.LoadPct), csvFloat(sm.BCharge), csvFloat(sm.TimeLeft),
			csvFloat(sm.BattV), csvFloat(sm.ITemp), csvInt(sm.NumXfers), csvInt(sm.TOnBatt),
		})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		s.logger.Warn("写入采样 CSV 失败", "error", err)
	}
}
