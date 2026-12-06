package notifier

import (
	"encoding/json"
	"fmt"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
)

// MaskedSecret 是接口返回时替换密钥的占位片段。
const MaskedSecret = "****"

func cfgString(cfg map[string]any, key string) string {
	v, ok := cfg[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func cfgInt(cfg map[string]any, key string, def int) int {
	v := cfgString(cfg, key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return int(f)
		}
		return def
	}
	return n
}

func cfgHeaders(cfg map[string]any) map[string]string {
	out := map[string]string{}
	raw, ok := cfg["headers"]
	if !ok || raw == nil {
		return out
	}
	switch t := raw.(type) {
	case map[string]any:
		for k, v := range t {
			out[k] = fmt.Sprint(v)
		}
	case map[string]string:
		for k, v := range t {
			out[k] = v
		}
	case string:
		_ = json.Unmarshal([]byte(t), &out)
	}
	return out
}

func validHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// ValidateChannel 校验渠道基础字段与配置。
func ValidateChannel(name, typ, minLevel string, cooldown int, configJSON string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("渠道名称不能为空")
	}
	if !validChannelType(typ) {
		return fmt.Errorf("不支持的渠道类型: %s", typ)
	}
	switch minLevel {
	case "info", "warning", "critical":
	default:
		return fmt.Errorf("min_level 必须是 info/warning/critical")
	}
	if cooldown < 0 || cooldown > 86400 {
		return fmt.Errorf("冷却时间需在 0-86400 秒之间")
	}
	cfg, err := decodeConfig(configJSON)
	if err != nil {
		return fmt.Errorf("配置不是合法 JSON: %w", err)
	}
	return validateConfig(typ, cfg)
}

func validateConfig(typ string, cfg map[string]any) error {
	switch typ {
	case "ntfy":
		if !validHTTPURL(cfgString(cfg, "server")) {
			return fmt.Errorf("ntfy server 地址不合法")
		}
		if cfgString(cfg, "topic") == "" {
			return fmt.Errorf("ntfy topic 不能为空")
		}
	case "gotify":
		if !validHTTPURL(cfgString(cfg, "server")) {
			return fmt.Errorf("gotify server 地址不合法")
		}
		if cfgString(cfg, "token") == "" {
			return fmt.Errorf("gotify token 不能为空")
		}
	case "webhook":
		if !validHTTPURL(cfgString(cfg, "url")) {
			return fmt.Errorf("webhook url 不合法")
		}
		method := strings.ToUpper(cfgString(cfg, "method"))
		switch method {
		case "", "GET", "POST", "PUT", "PATCH", "DELETE":
		default:
			return fmt.Errorf("webhook method 不合法")
		}
	case "wecom_app":
		if cfgString(cfg, "corpid") == "" || cfgString(cfg, "corpsecret") == "" {
			return fmt.Errorf("企业微信 corpid / corpsecret 不能为空")
		}
		if cfgInt(cfg, "agentid", 0) <= 0 {
			return fmt.Errorf("企业微信 agentid 必须是正整数")
		}
	case "wecom_bot":
		if !validHTTPURL(cfgString(cfg, "webhook_url")) {
			return fmt.Errorf("企业微信机器人 webhook_url 不合法")
		}
	case "telegram":
		if cfgString(cfg, "bot_token") == "" || cfgString(cfg, "chat_id") == "" {
			return fmt.Errorf("Telegram bot_token / chat_id 不能为空")
		}
		if proxy := cfgString(cfg, "proxy"); proxy != "" && !validHTTPURL(proxy) {
			return fmt.Errorf("Telegram proxy 地址不合法")
		}
	case "dingtalk":
		if !validHTTPURL(cfgString(cfg, "webhook_url")) {
			return fmt.Errorf("钉钉机器人 webhook_url 不合法")
		}
	case "feishu":
		if !validHTTPURL(cfgString(cfg, "webhook_url")) {
			return fmt.Errorf("飞书机器人 webhook_url 不合法")
		}
	case "bark":
		if server := cfgString(cfg, "server"); server != "" && !validHTTPURL(server) {
			return fmt.Errorf("Bark 服务器地址不合法")
		}
		if cfgString(cfg, "device_key") == "" {
			return fmt.Errorf("Bark 设备 Key 不能为空")
		}
	case "pushplus":
		if cfgString(cfg, "token") == "" {
			return fmt.Errorf("PushPlus token 不能为空")
		}
	case "serverchan":
		if cfgString(cfg, "sendkey") == "" {
			return fmt.Errorf("Server酱 SendKey 不能为空")
		}
	case "smtp":
		if cfgString(cfg, "host") == "" {
			return fmt.Errorf("SMTP 服务器地址不能为空")
		}
		if port := cfgInt(cfg, "port", 587); port < 1 || port > 65535 {
			return fmt.Errorf("SMTP 端口需在 1-65535 之间")
		}
		if _, err := mail.ParseAddress(cfgString(cfg, "from")); err != nil {
			return fmt.Errorf("发件人地址不合法")
		}
		if _, err := parseRecipients(cfgString(cfg, "to")); err != nil {
			return err
		}
		switch strings.ToLower(cfgString(cfg, "encryption")) {
		case "", "starttls", "tls", "none":
		default:
			return fmt.Errorf("SMTP 加密方式需为 starttls/tls/none")
		}
	default:
		return fmt.Errorf("未知渠道类型: %s", typ)
	}
	return nil
}

var secretKeys = []string{"token", "corpsecret", "bot_token", "secret", "device_key", "sendkey", "password"}

// MaskConfig 将渠道配置中的密钥替换为 **** + 后 4 位。
func MaskConfig(configJSON string) string {
	cfg, err := decodeConfig(configJSON)
	if err != nil {
		return configJSON
	}
	changed := false
	for _, key := range secretKeys {
		if _, ok := cfg[key]; !ok {
			continue
		}
		s := cfgString(cfg, key)
		if s == "" {
			continue
		}
		cfg[key] = maskSecret(s)
		changed = true
	}
	if !changed {
		return configJSON
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return configJSON
	}
	return string(b)
}

func maskSecret(s string) string {
	if len(s) <= 4 {
		return MaskedSecret
	}
	return MaskedSecret + s[len(s)-4:]
}

// MergeSecrets 在更新渠道时保留前端回传的脱敏密钥。
func MergeSecrets(newJSON, oldJSON string) string {
	newCfg, err := decodeConfig(newJSON)
	if err != nil {
		return newJSON
	}
	oldCfg, err := decodeConfig(oldJSON)
	if err != nil {
		return newJSON
	}
	changed := false
	for _, key := range secretKeys {
		nv := cfgString(newCfg, key)
		if nv == "" || !strings.Contains(nv, MaskedSecret) {
			continue
		}
		if ov := cfgString(oldCfg, key); ov != "" {
			newCfg[key] = ov
			changed = true
		}
	}
	if !changed {
		return newJSON
	}
	b, err := json.Marshal(newCfg)
	if err != nil {
		return newJSON
	}
	return string(b)
}
