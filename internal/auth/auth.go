package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/xushier/upscout/internal/store"
)

// ErrInvalidCredentials 表示用户名或密码错误。
var ErrInvalidCredentials = errors.New("用户名或密码错误")

// Auth 提供登录、会话与令牌管理。
type Auth struct {
	store  *store.Store
	logger *slog.Logger

	mu       sync.Mutex
	attempts map[string]*attempt
}

type attempt struct {
	failures    []time.Time
	lockedUntil time.Time
}

func New(st *store.Store, logger *slog.Logger) *Auth {
	return &Auth{store: st, logger: logger, attempts: make(map[string]*attempt)}
}

func randHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// TokenHash 返回 Token 的 SHA-256 十六进制摘要。
func TokenHash(token string) string { return hashToken(token) }

// HashPassword 使用 bcrypt cost 12 生成密码哈希。
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	return string(b), err
}

// VerifyPassword 校验密码与哈希是否匹配。
func VerifyPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// InitAdmin 首次启动时创建管理员；返回是否随机生成了密码。
func (a *Auth) InitAdmin(username, password string) (generatedPassword string, err error) {
	if _, err := a.store.GetAdmin(); err == nil {
		return "", nil
	}
	if strings.TrimSpace(username) == "" {
		username = "admin"
	}
	if password == "" {
		password = randomPassword(16)
		generatedPassword = password
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	return generatedPassword, a.store.CreateAdmin(username, hash)
}

func randomPassword(n int) string {
	const chars = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var sb strings.Builder
	for i := 0; i < n; i++ {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			sb.WriteByte('x')
			continue
		}
		sb.WriteByte(chars[idx.Int64()])
	}
	return sb.String()
}

// Login 校验账号密码并创建会话，返回 Cookie token 与过期时间。
func (a *Auth) Login(username, password string, remember bool) (token string, expires time.Time, err error) {
	admin, err := a.store.GetAdmin()
	if err != nil {
		return "", time.Time{}, ErrInvalidCredentials
	}
	if !strings.EqualFold(strings.TrimSpace(username), admin.Username) {
		return "", time.Time{}, ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password)) != nil {
		return "", time.Time{}, ErrInvalidCredentials
	}
	token, err = randHex(32)
	if err != nil {
		return "", time.Time{}, err
	}
	id, err := randHex(16)
	if err != nil {
		return "", time.Time{}, err
	}
	duration := 7 * 24 * time.Hour
	if remember {
		duration = 30 * 24 * time.Hour
	}
	expires = time.Now().Add(duration)
	if err := a.store.CreateSession(id, hashToken(token), expires.Unix()); err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}

// Session 是校验通过后的会话信息。
type Session struct {
	ID        string
	ExpiresAt int64
}

// ValidateSession 校验 Cookie token，并返回是否需要滑动续期。
func (a *Auth) ValidateSession(token string) (*Session, bool, error) {
	if token == "" {
		return nil, false, store.ErrNotFound
	}
	id, expires, err := a.store.FindSession(hashToken(token))
	if err != nil {
		return nil, false, err
	}
	s := &Session{ID: id, ExpiresAt: expires}
	needRenew := time.Until(time.Unix(expires, 0)) < 6*24*time.Hour
	return s, needRenew, nil
}

// RenewSession 将会话续期 7 天。
func (a *Auth) RenewSession(s *Session) (time.Time, error) {
	expires := time.Now().Add(7 * 24 * time.Hour)
	s.ExpiresAt = expires.Unix()
	return expires, a.store.ExtendSession(s.ID, expires.Unix())
}

// Logout 删除会话。
func (a *Auth) Logout(token string) error {
	if token == "" {
		return nil
	}
	id, _, err := a.store.FindSession(hashToken(token))
	if err != nil {
		return nil
	}
	return a.store.DeleteSession(id)
}

// CreateAPIToken 创建只读 API Token，明文仅返回一次。
func (a *Auth) CreateAPIToken(name string) (string, *store.APIToken, error) {
	if strings.TrimSpace(name) == "" {
		return "", nil, fmt.Errorf("Token 名称不能为空")
	}
	plain := "ups_" + mustRandHex(24)
	t, err := a.store.CreateAPIToken(strings.TrimSpace(name), hashToken(plain))
	if err != nil {
		return "", nil, err
	}
	return plain, t, nil
}

func mustRandHex(n int) string {
	s, err := randHex(n)
	if err != nil {
		panic(err)
	}
	return s
}

// ValidateAPIToken 校验 Bearer Token。
func (a *Auth) ValidateAPIToken(token string) error {
	if !strings.HasPrefix(token, "ups_") {
		return store.ErrNotFound
	}
	_, err := a.store.FindAPIToken(hashToken(token))
	return err
}

// LoginAllowed 判断该 IP 是否允许尝试登录。
func (a *Auth) LoginAllowed(ip string) (bool, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.attempts[ip]
	if e == nil {
		return true, 0
	}
	now := time.Now()
	if e.lockedUntil.After(now) {
		return false, int(e.lockedUntil.Sub(now).Seconds()) + 1
	}
	cutoff := now.Add(-time.Minute)
	kept := e.failures[:0]
	for _, t := range e.failures {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	e.failures = kept
	if len(e.failures) >= 5 {
		e.lockedUntil = now.Add(5 * time.Minute)
		return false, 300
	}
	return true, 0
}

// RecordLoginFailure 记录一次失败，达到 5 次锁定 5 分钟。
func (a *Auth) RecordLoginFailure(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	e := a.attempts[ip]
	if e == nil {
		e = &attempt{}
		a.attempts[ip] = e
	}
	cutoff := now.Add(-time.Minute)
	kept := e.failures[:0]
	for _, t := range e.failures {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	e.failures = append(kept, now)
	if len(e.failures) >= 5 {
		e.lockedUntil = now.Add(5 * time.Minute)
	}
	if len(a.attempts) > 5000 {
		for key, v := range a.attempts {
			if len(v.failures) == 0 && v.lockedUntil.Before(now) {
				delete(a.attempts, key)
			}
		}
	}
}

// ClearLoginFailures 登录成功后清理失败记录。
func (a *Auth) ClearLoginFailures(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.attempts, ip)
}
