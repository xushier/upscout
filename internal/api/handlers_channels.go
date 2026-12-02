package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/xushier/upscout/internal/notifier"
	"github.com/xushier/upscout/internal/store"
)

type channelRequest struct {
	Name     string          `json:"name"`
	Type     string          `json:"type"`
	Config   json.RawMessage `json:"config"`
	Enabled  *bool           `json:"enabled"`
	MinLevel string          `json:"min_level"`
	Cooldown *int            `json:"cooldown"`
}

type channelView struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	Type      string          `json:"type"`
	Config    json.RawMessage `json:"config"`
	Enabled   bool            `json:"enabled"`
	MinLevel  string          `json:"min_level"`
	Cooldown  int             `json:"cooldown"`
	CreatedAt int64           `json:"created_at"`
}

func maskedConfig(raw string) json.RawMessage {
	masked := notifier.MaskConfig(raw)
	if masked == "" || !json.Valid([]byte(masked)) {
		return json.RawMessage(`{}`)
	}
	return json.RawMessage(masked)
}

func (s *Server) handleListChannels(w http.ResponseWriter, _ *http.Request) {
	list, err := s.store.ListChannels()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "读取渠道失败")
		return
	}
	items := make([]channelView, 0, len(list))
	for _, c := range list {
		items = append(items, channelView{
			ID: c.ID, Name: c.Name, Type: c.Type, Config: maskedConfig(c.Config),
			Enabled: c.Enabled, MinLevel: c.MinLevel, Cooldown: c.Cooldown, CreatedAt: c.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "types": notifier.ChannelTypes})
}

func (s *Server) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	var req channelRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	cooldown := 300
	if req.Cooldown != nil {
		cooldown = *req.Cooldown
	}
	if req.MinLevel == "" {
		req.MinLevel = "info"
	}
	config := string(req.Config)
	if strings.TrimSpace(config) == "" {
		config = "{}"
	}
	if err := notifier.ValidateChannel(req.Name, req.Type, req.MinLevel, cooldown, config); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	c := &store.Channel{Name: strings.TrimSpace(req.Name), Type: req.Type, Config: config, Enabled: enabled, MinLevel: req.MinLevel, Cooldown: cooldown}
	if err := s.store.CreateChannel(c); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "保存渠道失败")
		return
	}
	writeJSON(w, http.StatusCreated, channelView{
		ID: c.ID, Name: c.Name, Type: c.Type, Config: maskedConfig(c.Config),
		Enabled: c.Enabled, MinLevel: c.MinLevel, Cooldown: c.Cooldown, CreatedAt: c.CreatedAt,
	})
}

func (s *Server) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	old, err := s.store.GetChannel(id)
	if err != nil {
		if !mapStoreError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal", "读取渠道失败")
		}
		return
	}
	var req channelRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	c := *old
	if strings.TrimSpace(req.Name) != "" {
		c.Name = strings.TrimSpace(req.Name)
	}
	if req.Type != "" {
		c.Type = req.Type
	}
	if len(req.Config) > 0 && string(req.Config) != "null" {
		c.Config = notifier.MergeSecrets(string(req.Config), old.Config)
	}
	if req.Enabled != nil {
		c.Enabled = *req.Enabled
	}
	if req.MinLevel != "" {
		c.MinLevel = req.MinLevel
	}
	if req.Cooldown != nil {
		c.Cooldown = *req.Cooldown
	}
	if err := notifier.ValidateChannel(c.Name, c.Type, c.MinLevel, c.Cooldown, c.Config); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	if err := s.store.UpdateChannel(&c); err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "保存渠道失败")
		return
	}
	writeJSON(w, http.StatusOK, channelView{
		ID: c.ID, Name: c.Name, Type: c.Type, Config: maskedConfig(c.Config),
		Enabled: c.Enabled, MinLevel: c.MinLevel, Cooldown: c.Cooldown, CreatedAt: c.CreatedAt,
	})
}

func (s *Server) handleDeleteChannel(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	if err := s.store.DeleteChannel(id); err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "删除渠道失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type channelTestRequest struct {
	ID     int64           `json:"id"`
	Name   string          `json:"name"`
	Type   string          `json:"type"`
	Config json.RawMessage `json:"config"`
}

func (s *Server) handleTestChannel(w http.ResponseWriter, r *http.Request) {
	var req channelTestRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	name, typ, config := req.Name, req.Type, string(req.Config)
	if req.ID > 0 {
		c, err := s.store.GetChannel(req.ID)
		if err != nil {
			if !mapStoreError(w, err) {
				writeError(w, http.StatusInternalServerError, "internal", "读取渠道失败")
			}
			return
		}
		name, typ, config = c.Name, c.Type, c.Config
	}
	if name == "" {
		name = typ
	}
	if typ == "" {
		writeError(w, http.StatusBadRequest, "invalid_config", "渠道类型不能为空")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result := s.notifier.Test(ctx, name, typ, config)
	writeJSON(w, http.StatusOK, result)
}
