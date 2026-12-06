package notifier

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

const smtpTimeout = 30 * time.Second

// sendSMTP 通过 SMTP 发送纯文本邮件，支持 STARTTLS、SSL/TLS 与明文三种模式。
func sendSMTP(ctx context.Context, cfg map[string]any, msg message) (int, string, error) {
	host := cfgString(cfg, "host")
	port := cfgInt(cfg, "port", 587)
	encryption := strings.ToLower(cfgString(cfg, "encryption"))
	if encryption == "" {
		encryption = "starttls"
	}
	username := cfgString(cfg, "username")
	password := cfgString(cfg, "password")

	fromAddr, err := mail.ParseAddress(cfgString(cfg, "from"))
	if err != nil {
		return 0, "", fmt.Errorf("发件人地址不合法: %w", err)
	}
	recipients, err := parseRecipients(cfgString(cfg, "to"))
	if err != nil {
		return 0, "", err
	}
	if len(recipients) == 0 {
		return 0, "", fmt.Errorf("收件人不能为空")
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, smtpTimeout)
		defer cancel()
	}
	deadline, _ := ctx.Deadline()
	dialer := &net.Dialer{Deadline: deadline}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return 0, "", fmt.Errorf("连接 SMTP 服务器失败: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadline)

	if encryption == "tls" {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: host})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return 0, "", fmt.Errorf("TLS 握手失败: %w", err)
		}
		conn = tlsConn
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return 0, "", fmt.Errorf("初始化 SMTP 会话失败: %w", err)
	}
	defer client.Close()
	if encryption == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return 0, "", fmt.Errorf("SMTP 服务器不支持 STARTTLS，请改用 SSL/TLS 或明文")
		}
		if err := client.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return 0, "", fmt.Errorf("STARTTLS 失败: %w", err)
		}
	}
	if username != "" {
		if err := client.Auth(smtp.PlainAuth("", username, password, host)); err != nil {
			return 0, "", fmt.Errorf("SMTP 认证失败: %w", err)
		}
	}
	if err := client.Mail(fromAddr.Address); err != nil {
		return 0, "", fmt.Errorf("设置发件人失败: %w", err)
	}
	for _, rcpt := range recipients {
		if err := client.Rcpt(rcpt); err != nil {
			return 0, "", fmt.Errorf("设置收件人 %s 失败: %w", rcpt, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return 0, "", fmt.Errorf("准备邮件正文失败: %w", err)
	}
	if _, err := w.Write([]byte(buildSMTPMessage(fromAddr.String(), strings.Join(recipients, ", "), msg))); err != nil {
		_ = w.Close()
		return 0, "", fmt.Errorf("写入邮件正文失败: %w", err)
	}
	if err := w.Close(); err != nil {
		return 0, "", fmt.Errorf("发送邮件正文失败: %w", err)
	}
	_ = client.Quit()
	return 0, "邮件已投递", nil
}

// parseRecipients 解析逗号、分号或换行分隔的收件人列表。
func parseRecipients(raw string) ([]string, error) {
	normalized := strings.NewReplacer(";", ",", "\r\n", ",", "\n", ",", "\r", ",").Replace(raw)
	list, err := mail.ParseAddressList(normalized)
	if err != nil {
		return nil, fmt.Errorf("收件人地址不合法: %w", err)
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item.Address != "" {
			out = append(out, item.Address)
		}
	}
	return out, nil
}

// buildSMTPMessage 生成使用 UTF-8 头部与 base64 正文的 MIME 邮件。
func buildSMTPMessage(from, to string, msg message) string {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("UTF-8", msg.Title) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")

	encoded := base64.StdEncoding.EncodeToString([]byte(msg.Body))
	for len(encoded) > 76 {
		b.WriteString(encoded[:76])
		b.WriteString("\r\n")
		encoded = encoded[76:]
	}
	b.WriteString(encoded)
	b.WriteString("\r\n")
	return b.String()
}
