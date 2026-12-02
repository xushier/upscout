package api

import (
	"encoding/json"
	"net/http"
	"strconv"
)

type eventView struct {
	ID        int64           `json:"id"`
	UPSID     *int64          `json:"ups_id"`
	UpsName   string          `json:"ups_name,omitempty"`
	UpsHost   string          `json:"ups_host,omitempty"`
	Type      string          `json:"type"`
	Level     string          `json:"level"`
	Message   string          `json:"message"`
	Detail    json.RawMessage `json:"detail,omitempty"`
	CreatedAt int64           `json:"created_at"`
	Notified  bool            `json:"notified"`
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	before := parseIntDefault(q.Get("before"), 0)
	upsID := parseIntDefault(q.Get("ups_id"), 0)
	level := q.Get("level")
	if level != "" && level != "info" && level != "warning" && level != "critical" {
		writeError(w, http.StatusBadRequest, "invalid_level", "level 仅支持 info / warning / critical")
		return
	}
	events, hasMore, err := s.store.ListEvents(limit, before, level, upsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "读取事件失败")
		return
	}
	upsList, _ := s.store.ListUps()
	names := map[int64]string{}
	hosts := map[int64]string{}
	for _, u := range upsList {
		names[u.ID] = u.Name
		hosts[u.ID] = u.Host
	}
	items := make([]eventView, 0, len(events))
	for _, e := range events {
		v := eventView{
			ID: e.ID, UPSID: e.UPSID, Type: e.Type, Level: e.Level, Message: e.Message,
			CreatedAt: e.CreatedAt, Notified: e.Notified,
		}
		if e.UPSID != nil {
			v.UpsName = names[*e.UPSID]
			v.UpsHost = hosts[*e.UPSID]
		}
		if e.Detail != "" && json.Valid([]byte(e.Detail)) {
			v.Detail = json.RawMessage(e.Detail)
		}
		items = append(items, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "has_more": hasMore})
}
