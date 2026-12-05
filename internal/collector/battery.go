package collector

import (
	"strings"
	"time"
)

// batteryDateLayouts 兼容 apcupsd 与 NUT 常见的电池日期写法。
var batteryDateLayouts = []string{
	"2006-01-02",
	"2006/01/02",
	"2006-1-2",
	"2006/1/2",
	"01/02/2006",
	"1/2/2006",
}

// ParseBatteryDate 解析电池安装日期，空值与无法识别的格式返回 false。
func ParseBatteryDate(value string) (time.Time, bool) {
	s := strings.TrimSpace(value)
	if s == "" {
		return time.Time{}, false
	}
	if fields := strings.Fields(s); len(fields) > 0 {
		s = fields[0]
	}
	for _, layout := range batteryDateLayouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// BatteryAgeMonths 返回电池已使用的完整月数。
func BatteryAgeMonths(value string, now time.Time) (int, bool) {
	installed, ok := ParseBatteryDate(value)
	if !ok || installed.After(now) {
		return 0, false
	}
	months := (now.Year()-installed.Year())*12 + int(now.Month()) - int(installed.Month())
	if now.Day() < installed.Day() {
		months--
	}
	if months < 0 {
		months = 0
	}
	return months, true
}
