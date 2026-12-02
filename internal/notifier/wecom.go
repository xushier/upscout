package notifier

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"
)

type wecomToken struct {
	Token   string
	Expires time.Time
}

var (
	wecomMu     sync.Mutex
	wecomTokens = map[string]wecomToken{}
)

func wecomAccessToken(ctx context.Context, client *http.Client, corpID, secret string) (string, error) {
	key := corpID + "|" + secret
	wecomMu.Lock()
	if t, ok := wecomTokens[key]; ok && time.Now().Before(t.Expires) {
		wecomMu.Unlock()
		return t.Token, nil
	}
	wecomMu.Unlock()

	endpoint := "https://qyapi.weixin.qq.com/cgi-bin/gettoken?corpid=" + url.QueryEscape(corpID) + "&corpsecret=" + url.QueryEscape(secret)
	status, body, err := doRequest(ctx, client, http.MethodGet, endpoint, nil, nil)
	if err != nil {
		return "", fmt.Errorf("获取企业微信 token 失败(%d): %w", status, err)
	}
	var resp struct {
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		return "", fmt.Errorf("解析企业微信 token 响应失败: %w", err)
	}
	if resp.ErrCode != 0 {
		return "", fmt.Errorf("企业微信 token 错误 %d: %s", resp.ErrCode, resp.ErrMsg)
	}
	expires := time.Now().Add(time.Duration(resp.ExpiresIn-300) * time.Second)
	if resp.ExpiresIn < 600 {
		expires = time.Now().Add(time.Duration(resp.ExpiresIn) * time.Second / 2)
	}
	wecomMu.Lock()
	wecomTokens[key] = wecomToken{Token: resp.AccessToken, Expires: expires}
	wecomMu.Unlock()
	return resp.AccessToken, nil
}

func sendWecomApp(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	token, err := wecomAccessToken(ctx, client, cfgString(cfg, "corpid"), cfgString(cfg, "corpsecret"))
	if err != nil {
		return 0, "", err
	}
	touser := cfgString(cfg, "touser")
	if touser == "" {
		touser = "@all"
	}
	payload, _ := json.Marshal(map[string]any{
		"touser":  touser,
		"msgtype": "text",
		"agentid": cfgInt(cfg, "agentid", 0),
		"text":    map[string]string{"content": msg.Title + "\n" + msg.Body},
	})
	endpoint := "https://qyapi.weixin.qq.com/cgi-bin/message/send?access_token=" + url.QueryEscape(token)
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
		return status, body, fmt.Errorf("企业微信应用错误 %d: %s", resp.ErrCode, resp.ErrMsg)
	}
	return status, body, nil
}

func sendWecomBot(ctx context.Context, client *http.Client, cfg map[string]any, msg message) (int, string, error) {
	content := "**" + msg.Title + "**\n" + msg.Body
	payload, _ := json.Marshal(map[string]any{
		"msgtype":  "markdown",
		"markdown": map[string]string{"content": content},
	})
	status, body, err := doRequest(ctx, client, http.MethodPost, cfgString(cfg, "webhook_url"), map[string]string{"Content-Type": "application/json"}, payload)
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
		return status, body, fmt.Errorf("企业微信机器人错误 %d: %s", resp.ErrCode, resp.ErrMsg)
	}
	return status, body, nil
}
