package collector

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const maxResponseBytes = 1 << 20

// FetchNIS 连接 apcupsd 的 NIS 端口并读取一次 status 响应。
// NIS 使用二进制帧协议：2 字节大端长度 + 消息内容，长度为 0 表示响应结束。
func FetchNIS(ctx context.Context, host string, port int, timeout time.Duration) (map[string]string, error) {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("连接 %s 失败: %w", addr, err)
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(timeout))

	const command = "status"
	request := make([]byte, 2+len(command))
	binary.BigEndian.PutUint16(request, uint16(len(command)))
	copy(request[2:], command)
	if _, err := conn.Write(request); err != nil {
		return nil, fmt.Errorf("发送 status 失败: %w", err)
	}

	fields := make(map[string]string, 32)
	lenBuf := make([]byte, 2)
	total := 0
	for {
		if _, err := io.ReadFull(conn, lenBuf); err != nil {
			if len(fields) > 0 && (err == io.EOF || err == io.ErrUnexpectedEOF) {
				break
			}
			return nil, nisReadError(err)
		}
		n := int(binary.BigEndian.Uint16(lenBuf))
		if n == 0 {
			break
		}
		total += n
		if total > maxResponseBytes {
			return nil, fmt.Errorf("响应超过 %d 字节", maxResponseBytes)
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return nil, nisReadError(err)
		}
		line := strings.TrimRight(string(buf), "\r\n")
		if key, value, ok := ParseLine(line); ok {
			fields[strings.ToUpper(key)] = value
		}
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("响应为空或格式不正确")
	}
	return fields, nil
}

func nisReadError(err error) error {
	if strings.Contains(strings.ToLower(err.Error()), "connection reset") {
		return fmt.Errorf("读取响应失败: %w（远端 apcupsd 主动断开连接，请确认 NETSERVER 已开启、NISIP 监听 0.0.0.0，并检查防火墙或访问控制）", err)
	}
	return fmt.Errorf("读取响应失败: %w", err)
}
