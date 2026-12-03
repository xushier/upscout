package collector

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const maxNUTResponseBytes = 256 << 10

// FetchNUT 通过 NUT upsd 协议读取指定 UPS 的全部变量。
func FetchNUT(ctx context.Context, host string, port int, upsName string, timeout time.Duration) (map[string]string, error) {
	upsName = strings.TrimSpace(upsName)
	if upsName == "" {
		upsName = "ups"
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("连接 %s 失败: %w", addr, err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return nil, fmt.Errorf("设置 NUT 超时失败: %w", err)
	}
	if _, err := fmt.Fprintf(conn, "LIST VAR %s\n", upsName); err != nil {
		return nil, fmt.Errorf("发送 NUT 请求失败: %w", err)
	}

	reader := bufio.NewReaderSize(conn, 32<<10)
	vars := make(map[string]string, 32)
	started := false
	total := 0
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if len(vars) > 0 && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)) {
				return nil, fmt.Errorf("NUT 响应不完整，未收到 END LIST VAR")
			}
			return nil, nutReadError(err)
		}
		total += len(line)
		if total > maxNUTResponseBytes {
			return nil, fmt.Errorf("NUT 响应超过 %d 字节限制", maxNUTResponseBytes)
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "NETVER "), strings.HasPrefix(upper, "NETSSL "):
			// NUT 2.8+ 的连接横幅，忽略。
		case strings.HasPrefix(upper, "BEGIN LIST VAR"):
			started = true
		case strings.HasPrefix(upper, "END LIST VAR"):
			if !started {
				return nil, fmt.Errorf("NUT 响应格式不正确: %s", line)
			}
			if len(vars) == 0 {
				return nil, fmt.Errorf("NUT 未返回 UPS %q 的任何变量", upsName)
			}
			return nutVarsToFields(vars), nil
		case strings.HasPrefix(upper, "ERR "):
			return nil, nutError(line)
		case strings.HasPrefix(upper, "VAR "):
			if name, value, ok := parseNutVarLine(line); ok {
				vars[name] = value
			}
		}
	}
}

// parseNutVarLine 解析 `VAR <ups> <name> "<value>"`。
func parseNutVarLine(line string) (name, value string, ok bool) {
	if len(line) < 4 || !strings.EqualFold(line[:3], "VAR") {
		return "", "", false
	}
	rest := strings.TrimSpace(line[3:])
	_, rest, ok = cutNutToken(rest)
	if !ok {
		return "", "", false
	}
	name, rest, ok = cutNutToken(rest)
	if !ok {
		return "", "", false
	}
	value = strings.TrimSpace(rest)
	if strings.HasPrefix(value, "\"") {
		value = strings.TrimPrefix(value, "\"")
		value = strings.TrimSuffix(value, "\"")
		value = strings.ReplaceAll(value, `\"`, `"`)
		value = strings.ReplaceAll(value, `\\`, `\`)
	}
	return name, value, true
}

func cutNutToken(s string) (token, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	idx := strings.IndexAny(s, " \t")
	if idx <= 0 {
		return "", "", false
	}
	return s[:idx], s[idx+1:], true
}

// nutVarsToFields 把 NUT 变量名映射为 UPScout 内部字段，未识别的变量原样保留。
func nutVarsToFields(vars map[string]string) map[string]string {
	fields := make(map[string]string, len(vars)+4)
	for name, value := range vars {
		lower := strings.ToLower(name)
		switch lower {
		case "ups.status":
			fields["STATUS"] = normalizeNutStatus(value)
		case "battery.runtime":
			fields["TIMELEFT"] = secondsToMinutes(value)
		case "battery.runtime.low":
			fields["MINTIMEL"] = secondsToMinutes(value)
		case "input.voltage":
			fields["LINEV"] = value
		case "output.voltage":
			fields["OUTPUTV"] = value
		case "ups.load":
			fields["LOADPCT"] = value
		case "battery.charge":
			fields["BCHARGE"] = value
		case "battery.voltage":
			fields["BATTV"] = value
		case "ups.temperature":
			fields["ITEMP"] = value
		case "input.frequency":
			fields["LINEFREQ"] = value
		case "battery.charge.low":
			fields["MBATTCHG"] = value
		case "input.transfer.low":
			fields["LOTRANS"] = value
		case "input.transfer.high":
			fields["HITRANS"] = value
		case "input.voltage.nominal":
			fields["NOMINV"] = value
		case "battery.voltage.nominal":
			fields["NOMBATTV"] = value
		case "ups.power.nominal":
			fields["NOMPOWER"] = value
		case "ups.delay.start":
			fields["DWAKE"] = value
		case "ups.delay.shutdown":
			fields["DSHUTD"] = value
		case "ups.model", "device.model":
			fields["MODEL"] = value
		case "ups.serial", "device.serial":
			fields["SERIALNO"] = value
		case "ups.mfr", "device.mfr":
			fields["MFG"] = value
		case "ups.firmware":
			fields["FIRMWARE"] = value
		case "ups.test.result":
			fields["SELFTEST"] = value
		case "ups.test.date":
			fields["LASTSTEST"] = value
		case "battery.date":
			fields["BATTDATE"] = value
		case "device.type", "driver.name", "driver.version", "driver.version.data", "driver.version.internal":
			// 驱动元数据不属于 UPS 状态，忽略。
		default:
			if strings.HasPrefix(lower, "driver.parameter.") {
				continue
			}
			fields[name] = value
		}
	}
	return fields
}

// normalizeNutStatus 将 NUT 状态词转换为内部四态判断可识别的文本。
func normalizeNutStatus(value string) string {
	upper := strings.ToUpper(value)
	tokens := strings.Fields(upper)
	has := func(target string) bool {
		for _, token := range tokens {
			if token == target {
				return true
			}
		}
		return false
	}
	switch {
	case has("LB") || has("FSD"):
		return "LOWBATT"
	case has("OB") || has("DISCHRG"):
		return "ONBATT"
	case has("OL") || has("CHRG") || has("BYPASS"):
		return "ONLINE"
	default:
		return upper
	}
}

func secondsToMinutes(value string) string {
	seconds, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return value
	}
	return strconv.FormatFloat(seconds/60, 'f', 1, 64)
}

func nutError(line string) error {
	detail := strings.TrimSpace(line[4:])
	fields := strings.Fields(detail)
	code := ""
	if len(fields) > 0 {
		code = strings.ToUpper(fields[0])
	}
	switch code {
	case "UNKNOWN-UPS":
		return fmt.Errorf("NUT 服务器上不存在该 UPS（%s），请检查 UPS 名称", detail)
	case "ACCESS-DENIED":
		return fmt.Errorf("NUT 拒绝访问（%s），请检查 upsd.conf 中的 LIST ACL", detail)
	case "DRIVER-NOT-CONNECTED":
		return fmt.Errorf("NUT 驱动未连接（%s），请检查 UPS 与服务器的连接", detail)
	case "DATA-STALE":
		return fmt.Errorf("NUT 数据已过期（%s），请检查驱动状态", detail)
	case "FEATURE-NOT-SUPPORTED":
		return fmt.Errorf("NUT 不支持该操作（%s）", detail)
	case "INVALID-ARGUMENT":
		return fmt.Errorf("NUT 请求参数无效（%s）", detail)
	default:
		return fmt.Errorf("NUT 返回错误: %s", detail)
	}
}

func nutReadError(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("NUT 服务器关闭了连接（请检查 upsd.conf 的 LIST ACL、防火墙或 UPS 名称）")
	}
	if strings.Contains(strings.ToLower(err.Error()), "connection reset") {
		return fmt.Errorf("读取 NUT 响应失败: %w（远端 upsd 主动断开，请检查 LIST ACL 与防火墙）", err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("读取 NUT 响应超时: %w", err)
	}
	return fmt.Errorf("读取 NUT 响应失败: %w", err)
}
