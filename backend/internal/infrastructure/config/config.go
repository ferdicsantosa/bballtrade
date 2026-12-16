package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// LoadEnv loads environment variables from standard local and VPS paths without overriding real OS env vars.
func LoadEnv() {
	candidates := []string{
		os.Getenv("BBALLTRADE_ENV_FILE"),
		"files/etc/bballtrade/.env",
		"backend/files/etc/bballtrade/.env",
		"/etc/bballtrade/.env",
		".env",
		"../.env",
	}
	for _, path := range candidates {
		if path == "" {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			_ = godotenv.Load(path)
			return
		}
	}
}

type Config struct {
	Server    ServerConfig
	Database  DatabaseConfig
	SalaryCap SalaryCapConfig
	LLM       LLMConfig
	Security  SecurityConfig
	RateLimit RateLimitConfig
}

type ServerConfig struct {
	Host               string
	Port               string
	CORSAllowedOrigins []string
	ReadTimeout        time.Duration
	WriteTimeout       time.Duration
	IdleTimeout        time.Duration
	ShutdownTimeout    time.Duration
}

func (s ServerConfig) Addr() string {
	return s.Host + ":" + s.Port
}

type DatabaseConfig struct {
	URL             string
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	SSLMode         string
	AutoMigrate     bool
	MaxOpenConns    int32
	MinIdleConns    int32
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

func (d DatabaseConfig) DSN() string {
	if d.URL != "" {
		return d.URL
	}
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s",
		d.User, d.Password, d.Host, d.Port, d.Name, d.SSLMode,
	)
}

type SalaryCapConfig struct {
	SalaryCapUSD   int64
	LuxuryTaxUSD   int64
	FirstApronUSD  int64
	SecondApronUSD int64
}

type LLMConfig struct {
	BaseURL       string
	APIKey        string
	DefaultModel  string
	FallbackModel string
	Timeout       time.Duration
}

type SecurityConfig struct {
	TurnstileSiteKey   string
	TurnstileSecretKey string
	CookieHMACSecret   string
	CookieSecure       bool
	CookieSameSite     string
	CookieTTL          time.Duration
	TrustProxyHeaders  bool
	VIPPasscode        string
}

type RateLimitConfig struct {
	ReadPerMinute int
	AIPerDay      int
}

// Load reads configuration from environment variables with sensible local-first defaults.
func Load() *Config {
	return &Config{
		Server: ServerConfig{
			Host:               getEnv("SERVER_HOST", "0.0.0.0"),
			Port:               getEnv("PORT", getEnv("SERVER_PORT", "8080")),
			CORSAllowedOrigins: splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000")),
			ReadTimeout:        getDuration("SERVER_READ_TIMEOUT", 30*time.Second),
			WriteTimeout:       getDuration("SERVER_WRITE_TIMEOUT", 90*time.Second),
			IdleTimeout:        getDuration("SERVER_IDLE_TIMEOUT", 120*time.Second),
			ShutdownTimeout:    getDuration("SERVER_SHUTDOWN_TIMEOUT", 15*time.Second),
		},
		Database: DatabaseConfig{
			URL:             getEnv("DATABASE_URL", ""),
			Host:            getEnv("DB_HOST", "localhost"),
			Port:            getEnv("DB_PORT", "5432"),
			User:            getEnv("DB_USER", "postgres"),
			Password:        getEnv("DB_PASSWORD", "postgres"),
			Name:            getEnv("DB_NAME", "bballtrade"),
			SSLMode:         getEnv("DB_SSL_MODE", "disable"),
			AutoMigrate:     getBool("DB_AUTO_MIGRATE", true),
			MaxOpenConns:    int32(getInt("DB_MAX_OPEN_CONNS", 20)),
			MinIdleConns:    int32(getInt("DB_MIN_IDLE_CONNS", 2)),
			ConnMaxLifetime: getDuration("DB_CONN_MAX_LIFETIME", 30*time.Minute),
			ConnMaxIdleTime: getDuration("DB_CONN_MAX_IDLE_TIME", 5*time.Minute),
		},
		SalaryCap: SalaryCapConfig{
			SalaryCapUSD:   getInt64("SALARY_CAP_USD", 140_588_000),
			LuxuryTaxUSD:   getInt64("LUXURY_TAX_USD", 170_814_000),
			FirstApronUSD:  getInt64("FIRST_APRON_USD", 178_132_000),
			SecondApronUSD: getInt64("SECOND_APRON_USD", 188_931_000),
		},
		LLM: LLMConfig{
			BaseURL:       getEnv("LLM_BASE_URL", "https://generativelanguage.googleapis.com/v1beta/openai"),
			APIKey:        getEnv("LLM_API_KEY", ""),
			DefaultModel:  getEnv("LLM_DEFAULT_MODEL", "gemini-3.5-flash-lite"),
			FallbackModel: getEnv("LLM_FALLBACK_MODEL", "gemini-3.5-flash-lite"),
			Timeout:       getDuration("LLM_TIMEOUT", 60*time.Second),
		},
		Security: SecurityConfig{
			TurnstileSiteKey:   getEnv("TURNSTILE_SITE_KEY", "1x00000000000000000000AA"),
			TurnstileSecretKey: getEnv("TURNSTILE_SECRET_KEY", "1x0000000000000000000000000000000AA"),
			CookieHMACSecret:   getEnv("COOKIE_HMAC_SECRET", "local-dev-change-this-secret-in-production"),
			CookieSecure:       getBool("COOKIE_SECURE", false),
			CookieSameSite:     getEnv("COOKIE_SAMESITE", "Lax"),
			CookieTTL:          getDuration("COOKIE_TTL", 30*time.Minute),
			TrustProxyHeaders:  getBool("TRUST_PROXY_HEADERS", false),
			VIPPasscode:        getEnv("VIP_PASSCODE", ""),
		},
		RateLimit: RateLimitConfig{
			ReadPerMinute: getInt("RATE_LIMIT_READ_PER_MIN", 60),
			AIPerDay:      getInt("RATE_LIMIT_AI_PER_DAY", 10),
		},
	}
}

func getEnv(key, defaultValue string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return defaultValue
}

func getInt(key string, defaultValue int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return defaultValue
}

func getInt64(key string, defaultValue int64) int64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil {
			return parsed
		}
	}
	return defaultValue
}

func getBool(key string, defaultValue bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
	}
	return defaultValue
}

func getDuration(key string, defaultValue time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := time.ParseDuration(v); err == nil {
			return parsed
		}
	}
	return defaultValue
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
