package notifier

import (
	"bufio"
	"context"
	"encoding/base64"
	"net"
	"strings"
	"testing"
	"time"
)

func TestParseRecipients(t *testing.T) {
	got, err := parseRecipients("a@example.com; b@example.com\nOps <c@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a@example.com", "b@example.com", "c@example.com"}
	if len(got) != len(want) {
		t.Fatalf("parseRecipients() = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("parseRecipients() = %v", got)
		}
	}
	if _, err := parseRecipients("not-an-email"); err == nil {
		t.Fatal("非法收件人应返回错误")
	}
}

func TestBuildSMTPMessage(t *testing.T) {
	msg := message{
		Title: "[严重] UPS 断电",
		Body:  "节点: 机房UPS\n状态: ONBATT",
		Level: "critical",
		Time:  time.Now(),
	}
	raw := buildSMTPMessage("UPScout <alerts@example.com>", "ops@example.com", msg)
	for _, want := range []string{
		"From: UPScout <alerts@example.com>\r\n",
		"To: ops@example.com\r\n",
		"MIME-Version: 1.0\r\n",
		"Content-Type: text/plain; charset=UTF-8\r\n",
		"Content-Transfer-Encoding: base64\r\n",
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("邮件缺少 %q\n%s", want, raw)
		}
	}
	if !strings.Contains(raw, "Subject: =?UTF-8?q?") {
		t.Fatalf("主题未编码: %s", raw)
	}

	parts := strings.SplitN(raw, "\r\n\r\n", 2)
	if len(parts) != 2 {
		t.Fatalf("邮件缺少头部与正文分隔: %s", raw)
	}
	encoded := strings.NewReplacer("\r\n", "").Replace(parts[1])
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if string(decoded) != msg.Body {
		t.Fatalf("正文 = %q, want %q", decoded, msg.Body)
	}
}

func TestSendSMTPPlain(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	received := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		reply := func(line string) {
			_, _ = writer.WriteString(line + "\r\n")
			_ = writer.Flush()
		}
		reply("220 fake ESMTP")
		var data strings.Builder
		inData := false
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if inData {
				if line == "." {
					inData = false
					reply("250 OK")
					continue
				}
				data.WriteString(line + "\n")
				continue
			}
			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				reply("250-fake")
				reply("250 OK")
			case upper == "DATA":
				inData = true
				reply("354 End data with <CR><LF>.<CR><LF>")
			case upper == "QUIT":
				reply("221 Bye")
				received <- data.String()
				return
			default:
				reply("250 OK")
			}
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	cfg := map[string]any{
		"host": "127.0.0.1", "port": float64(port), "encryption": "none",
		"from": "a@example.com", "to": "b@example.com",
	}
	status, resp, err := sendSMTP(context.Background(), cfg, message{
		Title: "UPS 断电", Body: "节点: 机房UPS", Level: "critical", Time: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if status != 0 || !strings.Contains(resp, "邮件已投递") {
		t.Fatalf("status=%d resp=%q", status, resp)
	}
	select {
	case body := <-received:
		if !strings.Contains(body, "Subject: ") || !strings.Contains(body, "Content-Type: text/plain; charset=UTF-8") {
			t.Fatalf("邮件内容不完整:\n%s", body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("未收到邮件数据")
	}
}
