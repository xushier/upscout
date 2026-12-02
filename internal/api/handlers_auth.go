package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/xushier/upscout/internal/auth"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	ip := s.realIP(r)
	if allowed, retry := s.auth.LoginAllowed(ip); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "登录尝试过于频繁，请稍后再试")
		return
	}
	token, expires, err := s.auth.Login(req.Username, req.Password, req.Remember)
	if err != nil {
		s.auth.RecordLoginFailure(ip)
		s.logger.Warn("登录失败", "username", req.Username, "ip", ip)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "用户名或密码错误")
		return
	}
	s.auth.ClearLoginFailures(ip)
	s.setSessionCookie(w, r, token, expires)
	admin, _ := s.store.GetAdmin()
	username := req.Username
	if admin != nil {
		username = admin.Username
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "username": username, "expires_at": expires.Unix()})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = s.auth.Logout(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := currentPrincipal(r)
	if p == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "未登录")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"username": p.Username, "kind": p.Kind})
}

type accountRequest struct {
	Username        string `json:"username"`
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (s *Server) handleAccountUpdate(w http.ResponseWriter, r *http.Request) {
	if !requireSession(w, r) {
		return
	}
	var req accountRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	admin, err := s.store.GetAdmin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "读取账号失败")
		return
	}
	if !auth.VerifyPassword(admin.PasswordHash, req.CurrentPassword) {
		writeError(w, http.StatusBadRequest, "invalid_password", "当前密码不正确")
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		writeError(w, http.StatusBadRequest, "invalid_username", "用户名不能为空")
		return
	}
	hash := admin.PasswordHash
	if req.NewPassword != "" {
		if len([]rune(req.NewPassword)) < 8 {
			writeError(w, http.StatusBadRequest, "weak_password", "新密码至少 8 位")
			return
		}
		hash, err = auth.HashPassword(req.NewPassword)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal", "密码处理失败")
			return
		}
	}
	if err := s.store.UpdateAdmin(username, hash); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "保存账号失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "username": username})
}
