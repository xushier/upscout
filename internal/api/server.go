package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/xushier/upscout/internal/auth"
	"github.com/xushier/upscout/internal/collector"
	"github.com/xushier/upscout/internal/config"
	"github.com/xushier/upscout/internal/notifier"
	"github.com/xushier/upscout/internal/store"
	"github.com/xushier/upscout/internal/version"
)

const sessionCookie = "upscout_session"

// Server 汇总 API 依赖。
type Server struct {
	store    *store.Store
	auth     *auth.Auth
	manager  *collector.Manager
	notifier *notifier.Notifier
	logger   *slog.Logger
	cfg      config.Config
	info     version.Info
	webFS    fs.FS
}

func New(st *store.Store, am *auth.Auth, mgr *collector.Manager, nt *notifier.Notifier, logger *slog.Logger, cfg config.Config, info version.Info, webFS fs.FS) *Server {
	return &Server{store: st, auth: am, manager: mgr, notifier: nt, logger: logger, cfg: cfg, info: info, webFS: webFS}
}

type principal struct {
	Kind     string
	Username string
	Session  *auth.Session
	TokenID  int64
}

type ctxKey int

const principalKey ctxKey = 1

// Routes 构建完整 HTTP 路由。
func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(s.requestLogger)
	r.Use(s.securityHeaders)

	r.Get("/healthz", s.handleHealthz)
	r.Get("/metrics", s.handleMetrics)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/login", s.handleLogin)
		r.Get("/meta", s.handleMeta)

		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.Use(s.originGuard)
			r.Post("/auth/logout", s.handleLogout)
			r.Get("/auth/me", s.handleMe)
			r.Put("/auth/account", s.handleAccountUpdate)

			r.Get("/ups", s.handleListUps)
			r.Post("/ups", s.handleCreateUps)
			r.Put("/ups/{id}", s.handleUpdateUps)
			r.Delete("/ups/{id}", s.handleDeleteUps)
			r.Post("/ups/{id}/link", s.handleLinkUps)
			r.Post("/ups/{id}/mute", s.handleMuteUps)
			r.Delete("/ups/{id}/mute", s.handleUnmuteUps)
			r.Get("/ups/{id}/samples", s.handleSamples)
			r.Get("/ups/{id}/samples/export", s.handleExportSamples)

			r.Get("/events", s.handleListEvents)
			r.Get("/events/export", s.handleExportEvents)

			r.Get("/alerts", s.handleListAlerts)
			r.Post("/alerts", s.handleCreateAlert)
			r.Put("/alerts/{id}", s.handleUpdateAlert)
			r.Delete("/alerts/{id}", s.handleDeleteAlert)

			r.Get("/channels", s.handleListChannels)
			r.Post("/channels", s.handleCreateChannel)
			r.Put("/channels/{id}", s.handleUpdateChannel)
			r.Delete("/channels/{id}", s.handleDeleteChannel)
			r.Post("/channels/test", s.handleTestChannel)

			r.Get("/settings", s.handleGetSettings)
			r.Put("/settings", s.handleUpdateSettings)

			r.Get("/tokens", s.handleListTokens)
			r.Post("/tokens", s.handleCreateToken)
			r.Delete("/tokens/{id}", s.handleDeleteToken)
		})
	})

	r.NotFound(s.serveStatic)
	return r
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": "UPScout", "version": s.info.Version})
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusNotFound, "not_found", "资源不存在")
		return
	}
	if s.webFS == nil {
		writeError(w, http.StatusNotFound, "not_found", "前端资源未构建")
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" || name == "." {
		name = "index.html"
	}
	if st, err := fs.Stat(s.webFS, name); err != nil || st.IsDir() {
		if path.Ext(name) != "" {
			writeError(w, http.StatusNotFound, "not_found", "资源不存在")
			return
		}
		name = "index.html"
	}
	data, err := fs.ReadFile(s.webFS, name)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "资源不存在")
		return
	}
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
			sess, needRenew, err := s.auth.ValidateSession(c.Value)
			if err == nil {
				username := "admin"
				if admin, err := s.store.GetAdmin(); err == nil {
					username = admin.Username
				}
				if needRenew {
					if expires, err := s.auth.RenewSession(sess); err == nil {
						s.setSessionCookie(w, r, c.Value, expires)
					}
				}
				p := &principal{Kind: "session", Username: username, Session: sess}
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
				return
			}
		}
		if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
			token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
			if id, err := s.store.FindAPIToken(hashToken(token)); err == nil {
				if r.Method != http.MethodGet && r.Method != http.MethodHead {
					writeError(w, http.StatusForbidden, "readonly_token", "API Token 仅支持只读访问")
					return
				}
				p := &principal{Kind: "token", Username: "api-token", TokenID: id}
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
				return
			}
		}
		writeError(w, http.StatusUnauthorized, "unauthorized", "未登录或登录已过期")
	})
}

func (s *Server) originGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "null" {
			u, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(u.Host, r.Host) {
				writeError(w, http.StatusForbidden, "csrf_rejected", "请求来源不合法")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.isSecure(r),
		Expires:  expires,
	})
}

func (s *Server) isSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return s.cfg.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) realIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" {
				return first
			}
		}
		if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (s *Server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		duration := time.Since(start)
		attrs := []any{"method", r.Method, "path", r.URL.Path, "status", sw.status, "duration_ms", duration.Milliseconds(), "ip", s.realIP(r)}
		if sw.status >= 500 {
			s.logger.Warn("请求异常", attrs...)
		} else if strings.HasPrefix(r.URL.Path, "/api/") {
			s.logger.Debug("API 请求", attrs...)
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return dec.Decode(v)
}

func currentPrincipal(r *http.Request) *principal {
	p, _ := r.Context().Value(principalKey).(*principal)
	return p
}

func requireSession(w http.ResponseWriter, r *http.Request) bool {
	p := currentPrincipal(r)
	if p == nil || p.Kind != "session" {
		writeError(w, http.StatusForbidden, "session_required", "该操作需要登录会话")
		return false
	}
	return true
}

func hashToken(token string) string {
	return auth.TokenHash(token)
}

func mapStoreError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "记录不存在")
		return true
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "该 host:port 已存在")
		return true
	}
	return false
}
