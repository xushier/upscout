package notifier

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

func sendTelegram(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	botToken := cfgString(cfg, "bot_token")
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", url.PathEscape(botToken))
	payload, _ := json.Marshal(map[string]any{
		"chat_id":                  cfgString(cfg, "chat_id"),
		"text":                     msg.Title + "\n" + msg.Body,
		"disable_web_page_preview": true,
	})
	useClient := client
	if proxy := cfgString(cfg, "proxy"); proxy != "" {
		proxyURL, err := url.Parse(proxy)
		if err != nil {
			return 0, "", fmt.Errorf("代理地址不合法: %w", err)
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = http.ProxyURL(proxyURL)
		useClient = &http.Client{Transport: transport, Timeout: client.Timeout}
	}
	status, body, err := doRequest(ctx, useClient, http.MethodPost, endpoint, map[string]string{"Content-Type": "application/json"}, payload)
	if err != nil {
		return status, body, err
	}
	var resp struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		return status, body, nil
	}
	if !resp.OK {
		return status, body, fmt.Errorf("Telegram 错误: %s", resp.Description)
	}
	return status, body, nil
}
