package api

import (
	"net/http"

	"github.com/xushier/upscout/internal/store"
)

func (s *Server) handleListTokens(w http.ResponseWriter, _ *http.Request) {
	list, err := s.store.ListAPITokens()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "读取 Token 失败")
		return
	}
	if list == nil {
		list = []store.APIToken{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

type createTokenRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	if !requireSession(w, r) {
		return
	}
	var req createTokenRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	plain, token, err := s.auth.CreateAPIToken(req.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": token.ID, "name": token.Name, "token": plain, "created_at": token.CreatedAt,
	})
}

func (s *Server) handleDeleteToken(w http.ResponseWriter, r *http.Request) {
	if !requireSession(w, r) {
		return
	}
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	if err := s.store.DeleteAPIToken(id); err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "删除 Token 失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
