package notifier

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/xushier/upscout/internal/store"
)

// Event 是待通知的事件。
type Event struct {
	ID        int64
	UPSID     *int64
	UpsName   string
	UpsHost   string
	Type      string
	Level     string
	Title     string
	Message   string
	Status    string
	Timestamp time.Time
}

// Notifier 负责渠道路由、级别过滤与冷却去重。
type Notifier struct {
	store  *store.Store
	logger *slog.Logger
	client *http.Client

	mu        sync.Mutex
	cooldowns map[string]time.Time
}

func New(st *store.Store, logger *slog.Logger) *Notifier {
	return &Notifier{
		store:     st,
		logger:    logger,
		client:    &http.Client{Timeout: 15 * time.Second},
		cooldowns: make(map[string]time.Time),
	}
}

func levelRank(level string) int {
	switch level {
	case "critical":
		return 2
	case "warning":
		return 1
	default:
		return 0
	}
}

// LevelLabel 返回中文级别标签。
func LevelLabel(level string) string {
	switch level {
	case "critical":
		return "严重"
	case "warning":
		return "警告"
	default:
		return "信息"
	}
}

func (n *Notifier) cooldownKey(channelID int64, ev Event) string {
	var upsID int64
	if ev.UPSID != nil {
		upsID = *ev.UPSID
	}
	return fmt.Sprintf("%d:%d:%s", channelID, upsID, ev.Type)
}

func (n *Notifier) inCooldown(channelID int64, ev Event, cooldown int) bool {
	if cooldown <= 0 || ev.Level == "critical" {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	key := n.cooldownKey(channelID, ev)
	last, ok := n.cooldowns[key]
	return ok && time.Since(last) < time.Duration(cooldown)*time.Second
}

func (n *Notifier) markSent(channelID int64, ev Event) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.cooldowns) > 2000 {
		cutoff := time.Now().Add(-24 * time.Hour)
		for k, v := range n.cooldowns {
			if v.Before(cutoff) {
				delete(n.cooldowns, k)
			}
		}
	}
	n.cooldowns[n.cooldownKey(channelID, ev)] = time.Now()
}

// Notify 将事件推送到所有匹配的已启用渠道，返回是否有渠道发送成功。
func (n *Notifier) Notify(ctx context.Context, ev Event) bool {
	channels, err := n.store.ListChannels()
	if err != nil {
		n.logger.Error("读取通知渠道失败", "error", err)
		return false
	}
	title := fmt.Sprintf("[%s] %s", LevelLabel(ev.Level), ev.Title)
	msg := message{
		Title:     title,
		Body:      ev.Message,
		Level:     ev.Level,
		EventType: ev.Type,
		UpsName:   ev.UpsName,
		UpsHost:   ev.UpsHost,
		Status:    ev.Status,
		Time:      ev.Timestamp,
	}
	anyOK := false
	for _, ch := range channels {
		if !ch.Enabled || levelRank(ev.Level) < levelRank(ch.MinLevel) {
			continue
		}
		if n.inCooldown(ch.ID, ev, ch.Cooldown) {
			n.logger.Debug("通知冷却中，跳过", "channel", ch.Name, "event", ev.Type)
			continue
		}
		cfg, err := decodeConfig(ch.Config)
		if err != nil {
			n.logger.Error("渠道配置无效", "channel", ch.Name, "error", err)
			continue
		}
		status, resp, err := send(ctx, n.client, ch.Type, cfg, msg)
		if err != nil {
			n.logger.Warn("通知发送失败", "channel", ch.Name, "type", ch.Type, "status", status, "error", err, "response", truncate(resp, 300))
			continue
		}
		anyOK = true
		n.markSent(ch.ID, ev)
		n.logger.Info("通知已发送", "channel", ch.Name, "type", ch.Type, "event", ev.Type)
	}
	if anyOK && ev.ID > 0 {
		if err := n.store.MarkEventNotified(ev.ID); err != nil {
			n.logger.Warn("标记事件已通知失败", "error", err)
		}
	}
	return anyOK
}

// SendDigest 将每日摘要发送到所有已启用渠道。
// 摘要属于用户显式启用的功能，忽略渠道最低级别与冷却限制。
func (n *Notifier) SendDigest(ctx context.Context, title, body string) bool {
	channels, err := n.store.ListChannels()
	if err != nil {
		n.logger.Error("读取通知渠道失败", "error", err)
		return false
	}
	msg := message{
		Title:     title,
		Body:      body,
		Level:     "info",
		EventType: "system.digest",
		Time:      time.Now(),
	}
	anyOK := false
	for _, ch := range channels {
		if !ch.Enabled {
			continue
		}
		cfg, err := decodeConfig(ch.Config)
		if err != nil {
			n.logger.Error("渠道配置无效", "channel", ch.Name, "error", err)
			continue
		}
		status, resp, err := send(ctx, n.client, ch.Type, cfg, msg)
		if err != nil {
			n.logger.Warn("每日摘要发送失败", "channel", ch.Name, "type", ch.Type, "status", status, "error", err, "response", truncate(resp, 300))
			continue
		}
		anyOK = true
		n.logger.Info("每日摘要已发送", "channel", ch.Name, "type", ch.Type)
	}
	return anyOK
}

// TestResult 是测试通知结果。
type TestResult struct {
	OK        bool   `json:"ok"`
	Status    int    `json:"status,omitempty"`
	LatencyMS int64  `json:"latency_ms"`
	Response  string `json:"response,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Test 使用给定渠道配置发送测试通知（不写事件、不触发冷却）。
func (n *Notifier) Test(ctx context.Context, name, typ, configJSON string) TestResult {
	cfg, err := decodeConfig(configJSON)
	if err != nil {
		return TestResult{OK: false, Error: "配置解析失败: " + err.Error()}
	}
	if err := validateConfig(typ, cfg); err != nil {
		return TestResult{OK: false, Error: err.Error()}
	}
	now := time.Now()
	msg := message{
		Title:     "UPScout 测试通知",
		Body:      fmt.Sprintf("[UPScout] 测试通知 · 渠道: %s · %s", name, now.Format("2006-01-02 15:04:05")),
		Level:     "info",
		EventType: "test",
		Time:      now,
	}
	start := time.Now()
	status, resp, err := send(ctx, n.client, typ, cfg, msg)
	latency := time.Since(start).Milliseconds()
	res := TestResult{Status: status, LatencyMS: latency, Response: truncate(strings.TrimSpace(resp), 500)}
	if err != nil {
		res.Error = err.Error()
		if res.Response == "" {
			res.Response = ""
		}
		return res
	}
	res.OK = true
	return res
}

type message struct {
	Title     string
	Body      string
	Level     string
	EventType string
	UpsName   string
	UpsHost   string
	Status    string
	Time      time.Time
}

func decodeConfig(raw string) (map[string]any, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}, nil
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func send(ctx context.Context, client *http.Client, typ string, cfg map[string]any, msg message) (int, string, error) {
	switch typ {
	case "ntfy":
		return sendNtfy(ctx, client, cfg, msg)
	case "gotify":
		return sendGotify(ctx, client, cfg, msg)
	case "webhook":
		return sendWebhook(ctx, client, cfg, msg)
	case "wecom_app":
		return sendWecomApp(ctx, client, cfg, msg)
	case "wecom_bot":
		return sendWecomBot(ctx, client, cfg, msg)
	case "telegram":
		return sendTelegram(ctx, client, cfg, msg)
	case "dingtalk":
		return sendDingTalk(ctx, client, cfg, msg)
	case "feishu":
		return sendFeishu(ctx, client, cfg, msg)
	case "bark":
		return sendBark(ctx, client, cfg, msg)
	case "pushplus":
		return sendPushPlus(ctx, client, cfg, msg)
	case "serverchan":
		return sendServerChan(ctx, client, cfg, msg)
	case "smtp":
		return sendSMTP(ctx, cfg, msg)
	default:
		return 0, "", fmt.Errorf("未知渠道类型: %s", typ)
	}
}

// ChannelTypes 是支持的渠道类型。
var ChannelTypes = []string{
	"ntfy", "gotify", "webhook", "wecom_app", "wecom_bot", "telegram",
	"dingtalk", "feishu", "bark", "pushplus", "serverchan", "smtp",
}

func validChannelType(typ string) bool {
	for _, t := range ChannelTypes {
		if t == typ {
			return true
		}
	}
	return false
}
