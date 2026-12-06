package collector

import (
	"strings"
	"testing"
	"time"
)

func fptr(v float64) *float64 { return &v }

func TestBuildDigest(t *testing.T) {
	now := time.Date(2026, 12, 6, 8, 0, 0, 0, time.Local)
	nodes := []DigestNode{
		{
			Name: "alpha", Host: "10.0.0.1", Status: "ONLINE",
			LineV: fptr(220.4), LoadPct: fptr(32), BCharge: fptr(100), TimeLeft: fptr(45),
			LastSuccess: now.Add(-10 * time.Second).Unix(), BatteryAgeMonths: 40,
		},
		{Name: "beta", Host: "10.0.0.2", Status: "COMM_LOST", LastSuccess: now.Add(-26 * time.Hour).Unix()},
		{Name: "gamma", Host: "10.0.0.3", Status: "LOWBATT", BCharge: fptr(12), TimeLeft: fptr(3), Muted: true},
	}
	stats := DigestStats{Events: 12, Critical: 1, Warning: 3, Outages: 1, OutageSeconds: 312, BatteryAgeLimit: 36}

	title, body := BuildDigest(nodes, stats, now)
	if !strings.Contains(title, "每日巡检摘要") || !strings.Contains(title, "2026-12-06") {
		t.Fatalf("标题不符合预期: %q", title)
	}
	for _, want := range []string{
		"共 3 台 | 在线 1 | 通信中断 1 | 电池供电 0 | 低电量 1",
		"电池健康提醒 1",
		"静默中 1",
		"近 24 小时: 12 个事件（严重 1 / 警告 3）",
		"断电: 1 次，累计 5 分 12 秒",
		"存在需要关注的节点或事件",
		"1. alpha (10.0.0.1)：在线 · 输入 220.4V · 负载 32% · 电量 100% · 续航 45 分钟 · 最后采集",
		"2. beta (10.0.0.2)：通信中断 · 最后成功",
		"3. gamma (10.0.0.3)：低电量 · 电量 12% · 续航 3 分钟（静默中）",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("摘要缺少 %q\n%s", want, body)
		}
	}
}

func TestBuildDigestNoNodes(t *testing.T) {
	now := time.Date(2026, 12, 6, 8, 0, 0, 0, time.Local)
	_, body := BuildDigest(nil, DigestStats{}, now)
	for _, want := range []string{
		"共 0 台",
		"断电: 0 次",
		"巡检结论: 节点状态正常",
		"暂无启用的 UPS 节点",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("摘要缺少 %q\n%s", want, body)
		}
	}
}
