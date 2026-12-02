package api

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

func (s *Server) handleMeta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.info)
}

func metricFloat(v *float64) string {
	if v == nil {
		return "NaN"
	}
	return fmt.Sprintf("%.3f", *v)
}

func escapeLabel(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, "\"", `\"`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	return v
}

func (s *Server) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	list, err := s.store.ListUps()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	snaps := s.manager.Snapshots()
	var b strings.Builder

	boolMetric := func(name, help string, value func(id int64) float64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
		for _, u := range list {
			fmt.Fprintf(&b, "%s{name=\"%s\",host=\"%s\"} %s\n", name, escapeLabel(u.Name), escapeLabel(u.Host), formatMetricValue(value(u.ID)))
		}
	}

	boolMetric("upscout_ups_online", "UPS 在线状态 (1=在线)", func(id int64) float64 {
		if snaps[id].Online {
			return 1
		}
		return 0
	})
	boolMetric("upscout_ups_on_battery", "UPS 是否使用电池 (1=是)", func(id int64) float64 {
		st := snaps[id].Status
		if st == "ONBATT" || st == "LOWBATT" {
			return 1
		}
		return 0
	})
	boolMetric("upscout_ups_low_battery", "UPS 是否低电量 (1=是)", func(id int64) float64 {
		if snaps[id].Status == "LOWBATT" {
			return 1
		}
		return 0
	})

	type seriesDef struct {
		metric string
		help   string
		get    func(id int64) *float64
	}
	defs := []seriesDef{
		{"upscout_line_voltage_volts", "输入电压 (V)", func(id int64) *float64 { return snaps[id].LineV }},
		{"upscout_load_percent", "负载百分比 (%)", func(id int64) *float64 { return snaps[id].LoadPct }},
		{"upscout_battery_charge_percent", "电池容量 (%)", func(id int64) *float64 { return snaps[id].BCharge }},
		{"upscout_battery_runtime_minutes", "电池剩余时间 (分钟)", func(id int64) *float64 { return snaps[id].TimeLeft }},
		{"upscout_battery_voltage_volts", "电池电压 (V)", func(id int64) *float64 { return snaps[id].BattV }},
		{"upscout_temperature_celsius", "温度 (℃)", func(id int64) *float64 { return snaps[id].ITemp }},
	}
	for _, def := range defs {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n", def.metric, def.help, def.metric)
		for _, u := range list {
			if v := def.get(u.ID); v != nil {
				fmt.Fprintf(&b, "%s{name=\"%s\",host=\"%s\"} %s\n", def.metric, escapeLabel(u.Name), escapeLabel(u.Host), metricFloat(v))
			}
		}
	}

	fmt.Fprintf(&b, "# HELP upscout_collect_success_total 采集成功次数\n# TYPE upscout_collect_success_total counter\n")
	for _, u := range list {
		fmt.Fprintf(&b, "upscout_collect_success_total{name=\"%s\",host=\"%s\"} %d\n", escapeLabel(u.Name), escapeLabel(u.Host), snaps[u.ID].SuccessTotal)
	}
	fmt.Fprintf(&b, "# HELP upscout_collect_failure_total 采集失败次数\n# TYPE upscout_collect_failure_total counter\n")
	for _, u := range list {
		fmt.Fprintf(&b, "upscout_collect_failure_total{name=\"%s\",host=\"%s\"} %d\n", escapeLabel(u.Name), escapeLabel(u.Host), snaps[u.ID].FailureTotal)
	}

	if counts, err := s.store.CountEventsByTypeLevel(); err == nil {
		b.WriteString("# HELP upscout_events_total 事件累计数量\n# TYPE upscout_events_total counter\n")
		keys := make([][2]string, 0, len(counts))
		for k := range counts {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i][0] == keys[j][0] {
				return keys[i][1] < keys[j][1]
			}
			return keys[i][0] < keys[j][0]
		})
		for _, k := range keys {
			fmt.Fprintf(&b, "upscout_events_total{type=\"%s\",level=\"%s\"} %d\n", escapeLabel(k[0]), escapeLabel(k[1]), counts[k])
		}
	}

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

func formatMetricValue(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%.3f", v)
}
