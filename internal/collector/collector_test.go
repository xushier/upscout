package collector

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/xushier/upscout/internal/store"
)

func TestParseNumber(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"231.0 Volts", 231.0, true},
		{"18.0 Percent", 18.0, true},
		{"-5.5", -5.5, true},
		{"  28.0 C ", 28.0, true},
		{"N/A", 0, false},
		{"", 0, false},
		{"abc", 0, false},
	}
	for _, c := range cases {
		got, ok := parseNumber(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseNumber(%q) = %v,%v want %v,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestParseFields(t *testing.T) {
	fields := map[string]string{
		"STATUS":   "ONBATT",
		"LINEV":    "230.0 Volts",
		"LOADPCT":  "18.0 Percent",
		"BCHARGE":  "100.0 Percent",
		"TIMELEFT": "28.0 Minutes",
		"BATTV":    "13.6 Volts",
		"ITEMP":    "28.0 C",
		"MODEL":    "Back-UPS 850",
		"SERIALNO": "AS1234567890",
		"HOSTNAME": "pve",
		"NUMXFERS": "3",
		"TONBATT":  "120 Seconds",
	}
	r := ParseFields(fields)
	if r.LineV == nil || *r.LineV != 230 {
		t.Fatalf("LINEV 解析错误: %v", r.LineV)
	}
	if r.NumXfers == nil || *r.NumXfers != 3 {
		t.Fatalf("NUMXFERS 解析错误: %v", r.NumXfers)
	}
	if r.TOnBatt == nil || *r.TOnBatt != 120 {
		t.Fatalf("TONBATT 解析错误: %v", r.TOnBatt)
	}
	if r.Model != "Back-UPS 850" || r.SerialNo != "AS1234567890" || r.Hostname != "pve" {
		t.Fatalf("设备信息解析错误: %+v", r)
	}
	if r.Raw["LINEV"] != "230.0 Volts" || r.Raw["TONBATT"] != "120 Seconds" {
		t.Fatalf("原始字段缺失: %+v", r.Raw)
	}
}

func TestParseFieldsWithoutLineV(t *testing.T) {
	// 部分 UPS（如 SANTAK TG-BOX）只上报输出电压，不上报输入电压/电池电压/温度。
	fields := map[string]string{
		"STATUS":   "ONLINE",
		"UPSNAME":  "TG-BOX850",
		"MODEL":    "SANTAK TG-BOX",
		"LOADPCT":  "19.0 Percent",
		"BCHARGE":  "100.0 Percent",
		"TIMELEFT": "26.0 Minutes",
		"OUTPUTV":  "230.0 Volts",
		"NUMXFERS": "0",
	}
	r := ParseFields(fields)
	if r.LineV != nil || r.BattV != nil || r.ITemp != nil {
		t.Fatalf("不应解析出不存在的字段: %+v", r)
	}
	if r.Raw["OUTPUTV"] != "230.0 Volts" {
		t.Fatalf("OUTPUTV 原始字段缺失: %+v", r.Raw)
	}
	if r.LoadPct == nil || *r.LoadPct != 19 {
		t.Fatalf("LOADPCT 解析错误: %v", r.LoadPct)
	}
}

func TestParseStatus(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	cases := []struct {
		raw      string
		bcharge  *float64
		timeleft *float64
		want     string
	}{
		{"ONLINE", f(100), f(30), "ONLINE"},
		{"ONBATT", f(90), f(20), "ONBATT"},
		{"LOWBATT", f(50), f(20), "LOWBATT"},
		{"ONBATT", f(15), f(20), "LOWBATT"},
		{"ONBATT", f(90), f(3), "LOWBATT"},
		{"", nil, nil, "UNKNOWN"},
	}
	for _, c := range cases {
		if got := ParseStatus(c.raw, c.bcharge, c.timeleft, 20, 5); got != c.want {
			t.Errorf("ParseStatus(%q) = %s want %s", c.raw, got, c.want)
		}
	}
}

func TestParseLine(t *testing.T) {
	k, v, ok := ParseLine("LINEV   : 231.0 Volts")
	if !ok || k != "LINEV" || v != "231.0 Volts" {
		t.Fatalf("ParseLine = %q,%q,%v", k, v, ok)
	}
	if _, _, ok := ParseLine("no colon"); ok {
		t.Fatal("无冒号行不应解析成功")
	}
}

func TestFetchNIS(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		// NIS 请求帧：2 字节大端长度 + "status"
		req := make([]byte, 8)
		if _, err := io.ReadFull(conn, req); err != nil {
			return
		}
		if binary.BigEndian.Uint16(req[:2]) != 6 || string(req[2:]) != "status" {
			return
		}
		lines := []string{
			"APC      : 001,036,0843",
			"STATUS   : ONLINE",
			"LINEV    : 231.0 Volts",
			"END APC  : 2026-12-02 18:00:00 +0800",
		}
		var resp []byte
		for _, line := range lines {
			frame := make([]byte, 2+len(line))
			binary.BigEndian.PutUint16(frame, uint16(len(line)))
			copy(frame[2:], line)
			resp = append(resp, frame...)
		}
		// 0 长度帧表示响应结束
		resp = append(resp, 0, 0)
		_, _ = conn.Write(resp)
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	fields, err := FetchNIS(context.Background(), "127.0.0.1", port, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(fields["STATUS"]) != "ONLINE" {
		t.Fatalf("STATUS = %q", fields["STATUS"])
	}
	if fields["LINEV"] != "231.0 Volts" {
		t.Fatalf("LINEV = %q", fields["LINEV"])
	}
}

func TestStateTransitions(t *testing.T) {
	cases := []struct {
		prev, next string
		want       []string
	}{
		{"ONLINE", "ONBATT", []string{"ups.power.out"}},
		{"ONBATT", "LOWBATT", []string{"ups.lowbattery"}},
		{"LOWBATT", "ONLINE", []string{"ups.power.back"}},
		{"LOWBATT", "ONBATT", []string{"ups.battery.recovered"}},
		{"ONBATT", "ONLINE", []string{"ups.power.back"}},
		{"ONLINE", "ONLINE", nil},
		{"UNKNOWN", "ONBATT", nil},
	}
	for _, c := range cases {
		got := StateTransitions(c.prev, c.next)
		var names []string
		for _, tr := range got {
			names = append(names, tr.Type)
		}
		if strings.Join(names, ",") != strings.Join(c.want, ",") {
			t.Errorf("StateTransitions(%s→%s) = %v want %v", c.prev, c.next, names, c.want)
		}
	}
}

func TestBatteryAgeMonths(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.Local)
	cases := []struct {
		value  string
		months int
		ok     bool
	}{
		{"2023-12-06", 36, true},
		{"2023-12-07", 35, true},
		{"2023/12/06", 36, true},
		{"12/06/2023", 36, true},
		{"2026-13-01", 0, false},
		{"", 0, false},
		{"N/A", 0, false},
		{"2027-01-01", 0, false},
	}
	for _, c := range cases {
		got, ok := BatteryAgeMonths(c.value, now)
		if ok != c.ok || (ok && got != c.months) {
			t.Errorf("BatteryAgeMonths(%q) = %d,%v want %d,%v", c.value, got, ok, c.months, c.ok)
		}
	}
}

func TestAlertRuleHelpers(t *testing.T) {
	rule := store.AlertRule{Metric: "load", Op: "gt", Threshold: 80}
	if !ruleMatches(rule, 80.1) || ruleMatches(rule, 80) {
		t.Fatal("高于阈值的匹配逻辑不正确")
	}
	if alertRuleCondition(rule) != "负载 高于 80%" {
		t.Fatalf("条件文案 = %q", alertRuleCondition(rule))
	}
	rule.Op = "lt"
	if !ruleMatches(rule, 79.9) || ruleMatches(rule, 80) {
		t.Fatal("低于阈值的匹配逻辑不正确")
	}
	if alertRuleCondition(rule) != "负载 低于 80%" {
		t.Fatalf("条件文案 = %q", alertRuleCondition(rule))
	}
	if got := formatAlertMetric("itemp", 45.26); got != "45.3 °C" {
		t.Fatalf("温度格式化 = %q", got)
	}
}
