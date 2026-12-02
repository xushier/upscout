package collector

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

const maxResponseBytes = 1 << 20

// FetchNIS 连接 apcupsd 的 NIS 端口并读取一次 status 响应。
func FetchNIS(ctx context.Context, host string, port int, timeout time.Duration) (map[string]string, error) {
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("连接 %s 失败: %w", addr, err)
	}
	defer conn.Close()

	deadline := time.Now().Add(timeout)
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write([]byte("status\n")); err != nil {
		return nil, fmt.Errorf("发送 status 失败: %w", err)
	}

	fields := make(map[string]string, 32)
	reader := bufio.NewReaderSize(conn, 4096)
	var read int
	for {
		line, err := reader.ReadString('\n')
		read += len(line)
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "END APC" {
			break
		}
		if trimmed != "" {
			if key, value, ok := ParseLine(trimmed); ok {
				fields[strings.ToUpper(key)] = value
			}
		}
		if err != nil {
			// 连接被关闭但已读到有效内容时，按响应结束处理。
			if len(fields) > 0 {
				break
			}
			if strings.Contains(strings.ToLower(err.Error()), "connection reset") {
				return nil, fmt.Errorf("读取响应失败: %w（远端 apcupsd 主动断开连接，请确认 NETSERVER 已开启、NISIP 监听 0.0.0.0，并检查防火墙或 hosts.allow/hosts.deny 是否放行 3551 端口）", err)
			}
			return nil, fmt.Errorf("读取响应失败: %w", err)
		}
		if read > maxResponseBytes {
			return nil, fmt.Errorf("响应超过 %d 字节", maxResponseBytes)
		}
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("响应为空或格式不正确")
	}
	return fields, nil
}
