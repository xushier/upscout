package config

import (
	"os"
	"strconv"
	"strings"
)

// Config 保存由环境变量注入的运行配置。
type Config struct {
	Port          string
	DataDir       string
	AdminUsername string
	AdminPassword string
	LogLevel      string
	TrustProxy    bool
	Timezone      string
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

// Load 从环境变量读取配置并填充默认值。
func Load() Config {
	trustProxy := true
	if v := env("TRUST_PROXY", "true"); v != "" {
		trustProxy, _ = strconv.ParseBool(v)
	}
	return Config{
		Port:          env("PORT", "8080"),
		DataDir:       env("DATA_DIR", "/data"),
		AdminUsername: env("ADMIN_USERNAME", "admin"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		LogLevel:      strings.ToLower(env("LOG_LEVEL", "info")),
		TrustProxy:    trustProxy,
		Timezone:      env("TZ", "Asia/Shanghai"),
	}
}
