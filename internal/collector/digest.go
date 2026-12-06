package collector

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// DigestNode 是每日摘要中的单台 UPS 信息。
type DigestNode struct {
	Name             string
	Host             string
	Status           string
	LineV            *float64
	LoadPct          *float64
	BCharge          *float64
	TimeLeft         *float64
	LastSuccess      int64
	Muted            bool
	BatteryAgeMonths int
}

// DigestStats 是摘要中的事件与电池统计。
type DigestStats struct {
	Events          int64
	Critical        int64
	Warning         int64
	Outages         int64
	OutageSeconds   int64
	BatteryAgeLimit int
}

// BuildDigest 生成每日巡检摘要的标题与正文。
func BuildDigest(nodes []DigestNode, stats DigestStats, now time.Time) (string, string) {
	var online, commLost, onBattery, lowBattery, muted, batteryHealth int
	for _, n := range nodes {
		switch n.Status {
		case "ONLINE":
			online++
		case "COMM_LOST":
			commLost++
		case "ONBATT":
			onBattery++
		case "LOWBATT":
			lowBattery++
		}
		if n.Muted {
			muted++
		}
		if stats.BatteryAgeLimit > 0 && n.BatteryAgeMonths >= stats.BatteryAgeLimit {
			batteryHealth++
		}
	}

	title := fmt.Sprintf("UPScout 每日巡检摘要 · %s", now.Format("2006-01-02"))
	var b strings.Builder
	fmt.Fprintf(&b, "节点: 共 %d 台 | 在线 %d | 通信中断 %d | 电池供电 %d | 低电量 %d",
		len(nodes), online, commLost, onBattery, lowBattery)
	if batteryHealth > 0 {
		fmt.Fprintf(&b, " | 电池健康提醒 %d", batteryHealth)
	}
	if muted > 0 {
		fmt.Fprintf(&b, " | 静默中 %d", muted)
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "近 24 小时: %d 个事件（严重 %d / 警告 %d）\n", stats.Events, stats.Critical, stats.Warning)
	if stats.Outages > 0 {
		fmt.Fprintf(&b, "断电: %d 次，累计 %s\n", stats.Outages, humanDuration(stats.OutageSeconds))
	} else {
		b.WriteString("断电: 0 次\n")
	}
	if commLost == 0 && onBattery == 0 && lowBattery == 0 && stats.Critical == 0 && stats.Warning == 0 {
		b.WriteString("巡检结论: 节点状态正常，近 24 小时无严重或警告事件。\n")
	} else {
		b.WriteString("巡检结论: 存在需要关注的节点或事件，请及时处理。\n")
	}

	if len(nodes) == 0 {
		b.WriteString("\n暂无启用的 UPS 节点。")
		return title, b.String()
	}

	sorted := make([]DigestNode, len(nodes))
	copy(sorted, nodes)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Name == sorted[j].Name {
			return sorted[i].Host < sorted[j].Host
		}
		return sorted[i].Name < sorted[j].Name
	})
	b.WriteString("\n")
	for i, n := range sorted {
		parts := []string{digestStatusLabel(n.Status)}
		if n.LineV != nil {
			parts = append(parts, fmt.Sprintf("输入 %.1fV", *n.LineV))
		}
		if n.LoadPct != nil {
			parts = append(parts, fmt.Sprintf("负载 %.0f%%", *n.LoadPct))
		}
		if n.BCharge != nil {
			parts = append(parts, fmt.Sprintf("电量 %.0f%%", *n.BCharge))
		}
		if n.TimeLeft != nil {
			parts = append(parts, fmt.Sprintf("续航 %.0f 分钟", *n.TimeLeft))
		}
		if n.LastSuccess > 0 {
			label := "最后采集 "
			if n.Status == "COMM_LOST" {
				label = "最后成功 "
			}
			parts = append(parts, label+digestTime(n.LastSuccess, now))
		}
		line := fmt.Sprintf("%d. %s (%s)：%s", i+1, n.Name, n.Host, strings.Join(parts, " · "))
		if n.Muted {
			line += "（静默中）"
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return title, strings.TrimRight(b.String(), "\n")
}

func digestStatusLabel(status string) string {
	switch status {
	case "ONLINE":
		return "在线"
	case "ONBATT":
		return "电池供电"
	case "LOWBATT":
		return "低电量"
	case "COMM_LOST":
		return "通信中断"
	default:
		return "未知"
	}
}

func digestTime(ts int64, now time.Time) string {
	t := time.Unix(ts, 0)
	if t.Format("2006-01-02") == now.Format("2006-01-02") {
		return t.Format("15:04:05")
	}
	return t.Format("2006-01-02 15:04")
}
