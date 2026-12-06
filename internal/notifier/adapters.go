package notifier

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func sendNtfy(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	server := strings.TrimRight(cfgString(cfg, "server"), "/")
	topic := cfgString(cfg, "topic")
	endpoint := server + "/" + url.PathEscape(topic)
	priority := cfgInt(cfg, "priority", 0)
	if priority <= 0 {
		priority = map[string]int{"critical": 5, "warning": 4, "info": 3}[msg.Level]
	}
	headers := map[string]string{
		"Title":    msg.Title,
		"Priority": strconv.Itoa(priority),
		"Tags":     "ups",
	}
	if token := cfgString(cfg, "token"); token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	return doRequest(ctx, client, http.MethodPost, endpoint, headers, []byte(msg.Body))
}

func sendGotify(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	server := strings.TrimRight(cfgString(cfg, "server"), "/")
	token := cfgString(cfg, "token")
	endpoint := fmt.Sprintf("%s/message?token=%s", server, url.QueryEscape(token))
	priority := cfgInt(cfg, "priority", 0)
	if priority <= 0 {
		priority = map[string]int{"critical": 9, "warning": 6, "info": 3}[msg.Level]
	}
	payload, _ := json.Marshal(map[string]any{
		"title":    msg.Title,
		"message":  msg.Body,
		"priority": priority,
	})
	return doRequest(ctx, client, http.MethodPost, endpoint, map[string]string{"Content-Type": "application/json"}, payload)
}

func sendWebhook(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	endpoint := cfgString(cfg, "url")
	method := strings.ToUpper(cfgString(cfg, "method"))
	if method == "" {
		method = http.MethodPost
	}
	headers := cfgHeaders(cfg)
	body := cfgString(cfg, "body_template")
	if body == "" {
		payload := map[string]any{
			"title":   msg.Title,
			"message": msg.Body,
			"level":   msg.Level,
			"event":   msg.EventType,
			"ups": map[string]any{
				"name":   msg.UpsName,
				"host":   msg.UpsHost,
				"status": msg.Status,
			},
			"timestamp": msg.Time.Format("2006-01-02T15:04:05-07:00"),
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return 0, "", err
		}
		body = string(b)
	} else {
		replacements := map[string]string{
			"{{title}}": msg.Title, "{{message}}": msg.Body, "{{level}}": msg.Level,
			"{{event}}": msg.EventType, "{{ups_name}}": msg.UpsName, "{{ups_host}}": msg.UpsHost,
			"{{status}}": msg.Status, "{{timestamp}}": msg.Time.Format("2006-01-02T15:04:05-07:00"),
		}
		for k, v := range replacements {
			body = strings.ReplaceAll(body, k, v)
		}
	}
	if _, ok := headers["Content-Type"]; !ok {
		headers["Content-Type"] = "application/json"
	}
	var payload []byte
	if method != http.MethodGet && method != http.MethodHead {
		payload = []byte(body)
	}
	return doRequest(ctx, client, method, endpoint, headers, payload)
}

func dingTalkSign(secret, timestamp string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "\n" + secret))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func sendDingTalk(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	endpoint := cfgString(cfg, "webhook_url")
	if secret := cfgString(cfg, "secret"); secret != "" {
		ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
		sep := "?"
		if strings.Contains(endpoint, "?") {
			sep = "&"
		}
		endpoint += sep + "timestamp=" + ts + "&sign=" + url.QueryEscape(dingTalkSign(secret, ts))
	}
	payload, _ := json.Marshal(map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": msg.Title,
			"text":  "### " + msg.Title + "\n\n" + strings.ReplaceAll(msg.Body, "\n", "\n\n"),
		},
	})
	status, body, err := doRequest(ctx, client, http.MethodPost, endpoint, map[string]string{"Content-Type": "application/json"}, payload)
	if err != nil {
		return status, body, err
	}
	var resp struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		return status, body, nil
	}
	if resp.ErrCode != 0 {
		return status, body, fmt.Errorf("钉钉机器人错误 %d: %s", resp.ErrCode, resp.ErrMsg)
	}
	return status, body, nil
}

func feishuSign(secret, timestamp string) string {
	mac := hmac.New(sha256.New, []byte(timestamp+"\n"+secret))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func sendFeishu(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	payload := map[string]any{
		"msg_type": "text",
		"content":  map[string]string{"text": msg.Title + "\n" + msg.Body},
	}
	if secret := cfgString(cfg, "secret"); secret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		payload["timestamp"] = ts
		payload["sign"] = feishuSign(secret, ts)
	}
	body, _ := json.Marshal(payload)
	status, respBody, err := doRequest(ctx, client, http.MethodPost, cfgString(cfg, "webhook_url"), map[string]string{"Content-Type": "application/json"}, body)
	if err != nil {
		return status, respBody, err
	}
	var resp struct {
		Code          int    `json:"code"`
		Msg           string `json:"msg"`
		StatusCode    int    `json:"StatusCode"`
		StatusMessage string `json:"StatusMessage"`
	}
	if err := json.Unmarshal([]byte(respBody), &resp); err != nil {
		return status, respBody, nil
	}
	if resp.Code != 0 {
		return status, respBody, fmt.Errorf("飞书机器人错误 %d: %s", resp.Code, resp.Msg)
	}
	if resp.StatusCode != 0 {
		return status, respBody, fmt.Errorf("飞书机器人错误 %d: %s", resp.StatusCode, resp.StatusMessage)
	}
	return status, respBody, nil
}

func sendBark(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	server := strings.TrimRight(cfgString(cfg, "server"), "/")
	if server == "" {
		server = "https://api.day.app"
	}
	endpoint := server + "/" + url.PathEscape(cfgString(cfg, "device_key"))
	payload := map[string]any{
		"title": msg.Title,
		"body":  msg.Body,
		"level": map[string]string{"critical": "critical", "warning": "timeSensitive", "info": "active"}[msg.Level],
	}
	if group := cfgString(cfg, "group"); group != "" {
		payload["group"] = group
	}
	body, _ := json.Marshal(payload)
	status, respBody, err := doRequest(ctx, client, http.MethodPost, endpoint, map[string]string{"Content-Type": "application/json"}, body)
	if err != nil {
		return status, respBody, err
	}
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(respBody), &resp); err != nil {
		return status, respBody, nil
	}
	if resp.Code != http.StatusOK {
		return status, respBody, fmt.Errorf("Bark 错误 %d: %s", resp.Code, resp.Message)
	}
	return status, respBody, nil
}

func sendPushPlus(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	payload := map[string]any{
		"token":    cfgString(cfg, "token"),
		"title":    msg.Title,
		"content":  msg.Title + "\n" + msg.Body,
		"template": "txt",
	}
	if topic := cfgString(cfg, "topic"); topic != "" {
		payload["topic"] = topic
	}
	body, _ := json.Marshal(payload)
	status, respBody, err := doRequest(ctx, client, http.MethodPost, "https://www.pushplus.plus/send", map[string]string{"Content-Type": "application/json"}, body)
	if err != nil {
		return status, respBody, err
	}
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal([]byte(respBody), &resp); err != nil {
		return status, respBody, nil
	}
	if resp.Code != http.StatusOK {
		return status, respBody, fmt.Errorf("PushPlus 错误 %d: %s", resp.Code, resp.Msg)
	}
	return status, respBody, nil
}

func sendServerChan(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	endpoint := "https://sctapi.ftqq.com/" + url.PathEscape(cfgString(cfg, "sendkey")) + ".send"
	body, _ := json.Marshal(map[string]string{"title": msg.Title, "desp": msg.Body})
	status, respBody, err := doRequest(ctx, client, http.MethodPost, endpoint, map[string]string{"Content-Type": "application/json"}, body)
	if err != nil {
		return status, respBody, err
	}
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(respBody), &resp); err != nil {
		return status, respBody, nil
	}
	if resp.Code != 0 {
		return status, respBody, fmt.Errorf("Server酱错误 %d: %s", resp.Code, resp.Message)
	}
	return status, respBody, nil
}
