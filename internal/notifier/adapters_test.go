package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateConfigNewChannels(t *testing.T) {
	cases := []struct {
		name    string
		typ     string
		config  string
		wantErr bool
	}{
		{"dingtalk ok", "dingtalk", `{"webhook_url":"https://oapi.dingtalk.com/robot/send?access_token=x"}`, false},
		{"dingtalk bad url", "dingtalk", `{"webhook_url":"ftp://example.com"}`, true},
		{"feishu ok", "feishu", `{"webhook_url":"https://open.feishu.cn/open-apis/bot/v2/hook/x"}`, false},
		{"feishu missing url", "feishu", `{}`, true},
		{"bark default server", "bark", `{"device_key":"abc"}`, false},
		{"bark bad server", "bark", `{"server":"not-a-url","device_key":"abc"}`, true},
		{"bark missing key", "bark", `{}`, true},
		{"pushplus ok", "pushplus", `{"token":"t"}`, false},
		{"pushplus missing token", "pushplus", `{}`, true},
		{"serverchan ok", "serverchan", `{"sendkey":"s"}`, false},
		{"serverchan missing key", "serverchan", `{}`, true},
		{"smtp ok", "smtp", `{"host":"smtp.example.com","port":587,"from":"UPScout <a@example.com>","to":"b@example.com"}`, false},
		{"smtp multiple recipients", "smtp", `{"host":"smtp.example.com","from":"a@example.com","to":"b@example.com; c@example.com"}`, false},
		{"smtp missing host", "smtp", `{"from":"a@example.com","to":"b@example.com"}`, true},
		{"smtp bad port", "smtp", `{"host":"smtp.example.com","port":70000,"from":"a@example.com","to":"b@example.com"}`, true},
		{"smtp bad from", "smtp", `{"host":"smtp.example.com","from":"not-an-email","to":"b@example.com"}`, true},
		{"smtp bad to", "smtp", `{"host":"smtp.example.com","from":"a@example.com","to":"not-an-email"}`, true},
		{"smtp bad encryption", "smtp", `{"host":"smtp.example.com","encryption":"ssl","from":"a@example.com","to":"b@example.com"}`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateChannel("测试渠道", tc.typ, "info", 0, tc.config)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateChannel() err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestMaskConfigNewSecrets(t *testing.T) {
	masked := MaskConfig(`{"secret":"SECret1234","device_key":"device5678","sendkey":"SCTabcd","password":"mailpass1234"}`)
	for _, want := range []string{"****1234", "****5678", "****abcd"} {
		if !strings.Contains(masked, want) {
			t.Fatalf("MaskConfig() = %s, 缺少脱敏片段 %s", masked, want)
		}
	}
	if strings.Contains(masked, "SECret1234") {
		t.Fatalf("MaskConfig() 未脱敏 secret: %s", masked)
	}
	if strings.Contains(masked, "mailpass1234") {
		t.Fatalf("MaskConfig() 未脱敏 password: %s", masked)
	}
}

func TestSignatureVectors(t *testing.T) {
	if got, want := dingTalkSign("SECtest", "1700000000000"), "aZLLrriXgn05YbwaGR7knYsLeJADjr9NwLaNNKpxh4g="; got != want {
		t.Fatalf("dingTalkSign() = %s, want %s", got, want)
	}
	if got, want := feishuSign("feishu-secret", "1700000000"), "OrBzY1Y01Gq+HgJsl+7OfWcMVwc7YocohQm5iiZwjhU="; got != want {
		t.Fatalf("feishuSign() = %s, want %s", got, want)
	}
}

func TestSendDingTalkWithSecret(t *testing.T) {
	var payload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts := r.URL.Query().Get("timestamp")
		if ts == "" {
			t.Error("缺少 timestamp 参数")
		}
		if got := r.URL.Query().Get("sign"); got != dingTalkSign("sec", ts) {
			t.Errorf("sign = %s, 与预期签名不一致", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("解析请求体失败: %v", err)
		}
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	status, _, err := sendDingTalk(context.Background(), srv.Client(), map[string]any{
		"webhook_url": srv.URL + "/robot/send?access_token=x",
		"secret":      "sec",
	}, message{Title: "断电告警", Body: "第一行\n第二行", Level: "warning"})
	if err != nil {
		t.Fatalf("sendDingTalk() error = %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	if payload["msgtype"] != "markdown" {
		t.Fatalf("msgtype = %v", payload["msgtype"])
	}
}

func TestSendFeishu(t *testing.T) {
	var payload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("解析请求体失败: %v", err)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"success"}`))
	}))
	defer srv.Close()

	_, _, err := sendFeishu(context.Background(), srv.Client(), map[string]any{
		"webhook_url": srv.URL,
		"secret":      "feishu-secret",
	}, message{Title: "测试", Body: "正文", Level: "info"})
	if err != nil {
		t.Fatalf("sendFeishu() error = %v", err)
	}
	ts, _ := payload["timestamp"].(string)
	if ts == "" || payload["sign"] != feishuSign("feishu-secret", ts) {
		t.Fatalf("飞书签名参数不正确: %#v", payload)
	}
	if payload["msg_type"] != "text" {
		t.Fatalf("msg_type = %v", payload["msg_type"])
	}
}

func TestSendFeishuError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":9499,"msg":"sign match fail"}`))
	}))
	defer srv.Close()

	_, _, err := sendFeishu(context.Background(), srv.Client(), map[string]any{"webhook_url": srv.URL}, message{Title: "测试"})
	if err == nil || !strings.Contains(err.Error(), "sign match fail") {
		t.Fatalf("期望返回飞书错误，实际 err=%v", err)
	}
}

func TestSendBark(t *testing.T) {
	var payload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/device123" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("解析请求体失败: %v", err)
		}
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer srv.Close()

	_, _, err := sendBark(context.Background(), srv.Client(), map[string]any{
		"server":     srv.URL,
		"device_key": "device123",
	}, message{Title: "警告", Body: "正文", Level: "warning"})
	if err != nil {
		t.Fatalf("sendBark() error = %v", err)
	}
	if payload["level"] != "timeSensitive" {
		t.Fatalf("level = %v", payload["level"])
	}
}
