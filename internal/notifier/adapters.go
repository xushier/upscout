package notifier

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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
