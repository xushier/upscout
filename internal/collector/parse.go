package collector

import (
	"regexp"
	"strconv"
	"strings"
)

var numberPrefix = regexp.MustCompile(`^[-+]?(?:\d+\.?\d*|\.\d+)`)

// Reading 是解析后的 UPS 数据。
type Reading struct {
	StatusRaw string
	LineV     *float64
	LoadPct   *float64
	BCharge   *float64
	TimeLeft  *float64
	BattV     *float64
	ITemp     *float64
	NumXfers  *int64
	TOnBatt   *int64
	Model     string
	SerialNo  string
	Firmware  string
	Hostname  string
	BattDate  string
	Raw       map[string]string
}

// ParseFields 将采集到的键值对转换为结构化读数（兼容 apcupsd 与 NUT）。
func ParseFields(fields map[string]string) Reading {
	raw := make(map[string]string, len(fields))
	lookup := make(map[string]string, len(fields))
	for k, v := range fields {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		value := strings.TrimSpace(v)
		raw[key] = value
		lookup[strings.ToUpper(key)] = value
	}
	get := func(key string) string { return lookup[key] }
	r := Reading{
		StatusRaw: get("STATUS"),
		LineV:     parseFloatPtr(get("LINEV")),
		LoadPct:   parseFloatPtr(get("LOADPCT")),
		BCharge:   parseFloatPtr(get("BCHARGE")),
		TimeLeft:  parseFloatPtr(get("TIMELEFT")),
		BattV:     parseFloatPtr(get("BATTV")),
		ITemp:     parseFloatPtr(get("ITEMP")),
		NumXfers:  parseIntPtr(get("NUMXFERS")),
		TOnBatt:   parseIntPtr(get("TONBATT")),
		Model:     get("MODEL"),
		SerialNo:  get("SERIALNO"),
		Firmware:  get("FIRMWARE"),
		Hostname:  get("HOSTNAME"),
		BattDate:  firstNonEmpty(get("BATTDATE"), get("BATTERY.DATE"), get("BATTERY.MFR.DATE")),
		Raw:       raw,
	}
	return r
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ParseStatus 根据原始状态与阈值规则计算四态状态。
func ParseStatus(statusRaw string, bcharge, timeleft *float64, batteryLow, runtimeLow float64) string {
	upper := strings.ToUpper(statusRaw)
	if strings.Contains(upper, "LOWBATT") {
		return "LOWBATT"
	}
	if bcharge != nil && *bcharge <= batteryLow {
		return "LOWBATT"
	}
	if timeleft != nil && *timeleft <= runtimeLow {
		return "LOWBATT"
	}
	if strings.Contains(upper, "ONBATT") {
		return "ONBATT"
	}
	if strings.Contains(upper, "ONLINE") {
		return "ONLINE"
	}
	return "UNKNOWN"
}

// ParseLine 将 apcaccess 响应文本解析为键值对。
func ParseLine(line string) (key, value string, ok bool) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:idx])
	value = strings.TrimSpace(line[idx+1:])
	if key == "" {
		return "", "", false
	}
	return key, value, true
}

func parseFloatPtr(s string) *float64 {
	v, ok := parseNumber(s)
	if !ok {
		return nil
	}
	return &v
}

func parseIntPtr(s string) *int64 {
	v, ok := parseNumber(s)
	if !ok {
		return nil
	}
	n := int64(v)
	return &n
}

// parseNumber 取字符串开头的数值，忽略单位后缀；空值与 N/A 返回 false。
func parseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(strings.ToUpper(s), "N/A") {
		return 0, false
	}
	m := numberPrefix.FindString(s)
	if m == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
