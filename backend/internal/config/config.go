package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Supported APP_ENV values. Anything else is rejected at startup.
const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvStaging     = "staging"
	EnvProduction  = "production"
)

// MinJWTSecretBytes is the minimum HS256 signing secret length (RFC 7518 §3.2).
const MinJWTSecretBytes = 32

type Config struct {
	App struct {
		Env               string
		Port              string
		ReadHeaderTimeout time.Duration
		ReadTimeout       time.Duration
		WriteTimeout      time.Duration
		IdleTimeout       time.Duration
		// EnableDevAuth registers POST /auth/register-dev. Never allowed in production.
		EnableDevAuth bool
		// TrustedProxies lists the reverse proxy IPs/CIDRs whose X-Forwarded-For is honoured.
		// Empty means none: the client IP is always the TCP peer address.
		TrustedProxies []string
	}
	DB struct {
		User     string
		Password string
		Name     string
		Host     string
		Port     string
		MaxConns int32
		MinConns int32
	}
	Redis struct {
		Host string
		Port string
	}
	JWT struct {
		Secret     string
		AccessTTL  time.Duration
		RefreshTTL time.Duration
	}
	AWS struct {
		Region   string
		Endpoint string
	}
	S3PublicURL string
}

// LoadConfig reads the configuration from the environment (plus a .env file in the working
// directory, if present). It fails closed: an unknown APP_ENV, a malformed value or a
// forbidden combination is an error instead of a silent fallback.
func LoadConfig() (*Config, error) {
	_ = godotenv.Load()

	var errs []error
	cfg := &Config{}

	cfg.App.Env = strings.ToLower(strings.TrimSpace(getEnv("APP_ENV", EnvDevelopment)))
	cfg.App.Port = getEnv("API_PORT", "8080")
	cfg.App.ReadHeaderTimeout = getEnvDuration("API_READ_HEADER_TIMEOUT", 5*time.Second, &errs)
	cfg.App.ReadTimeout = getEnvDuration("API_READ_TIMEOUT", 10*time.Second, &errs)
	cfg.App.WriteTimeout = getEnvDuration("API_WRITE_TIMEOUT", 30*time.Second, &errs)
	cfg.App.IdleTimeout = getEnvDuration("API_IDLE_TIMEOUT", 60*time.Second, &errs)
	cfg.App.EnableDevAuth = getEnvBool("ENABLE_DEV_AUTH", false, &errs)
	cfg.App.TrustedProxies = getEnvIPList("TRUSTED_PROXIES", &errs)

	cfg.DB.User = getEnv("DB_USER", "fc_user")
	cfg.DB.Password = getEnv("DB_PASSWORD", "fc_password")
	cfg.DB.Name = getEnv("DB_NAME", "fitchallenge")
	cfg.DB.Host = getEnv("DB_HOST", "postgres")
	cfg.DB.Port = getEnv("DB_PORT", "5432")
	cfg.DB.MaxConns = getEnvInt("DB_MAX_CONNS", 10, &errs)
	cfg.DB.MinConns = getEnvInt("DB_MIN_CONNS", 2, &errs)

	cfg.Redis.Host = getEnv("REDIS_HOST", "redis")
	cfg.Redis.Port = getEnv("REDIS_PORT", "6379")

	cfg.JWT.Secret = getEnv("JWT_SECRET", "")
	cfg.JWT.AccessTTL = getEnvDuration("JWT_ACCESS_TOKEN_TTL", 15*time.Minute, &errs)
	cfg.JWT.RefreshTTL = getEnvDuration("JWT_REFRESH_TOKEN_TTL", 7*24*time.Hour, &errs)

	cfg.AWS.Region = getEnv("AWS_DEFAULT_REGION", "us-east-1")
	cfg.AWS.Endpoint = getEnv("AWS_ENDPOINT_URL", "")

	cfg.S3PublicURL = getEnv("S3_PUBLIC_URL", "http://localhost:4566")

	switch cfg.App.Env {
	case EnvDevelopment, EnvTest, EnvStaging, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV %q is not one of development, test, staging, production", cfg.App.Env))
	}
	if cfg.App.EnableDevAuth && cfg.IsProduction() {
		errs = append(errs, errors.New("ENABLE_DEV_AUTH must not be true in production"))
	}
	if cfg.JWT.AccessTTL <= 0 || cfg.JWT.RefreshTTL <= 0 {
		errs = append(errs, errors.New("JWT_ACCESS_TOKEN_TTL and JWT_REFRESH_TOKEN_TTL must be positive"))
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	log.Println("✅ Configuration loaded successfully")
	return cfg, nil
}

// RequireJWTSecret validates the token signing secret. Only binaries that issue or verify
// JWTs call it, so workers and CLIs don't need the secret.
//
// A configured secret must be at least MinJWTSecretBytes long. Only development and test may
// omit it: they get a random per-process secret, so tokens die with the process.
func (c *Config) RequireJWTSecret() error {
	if c.JWT.Secret == "" && c.IsLocal() {
		buf := make([]byte, MinJWTSecretBytes)
		if _, err := rand.Read(buf); err != nil {
			return fmt.Errorf("generate ephemeral JWT secret: %w", err)
		}
		c.JWT.Secret = hex.EncodeToString(buf)
		slog.Warn("JWT_SECRET not set; using an ephemeral secret, tokens are invalidated on restart")
		return nil
	}
	if len(c.JWT.Secret) < MinJWTSecretBytes {
		return fmt.Errorf("JWT_SECRET must be at least %d bytes (generate one with: openssl rand -hex 32)", MinJWTSecretBytes)
	}
	return nil
}

// IsProduction reports whether the app runs in production.
func (c *Config) IsProduction() bool { return c.App.Env == EnvProduction }

// IsLocal reports whether the app runs on a developer machine or in tests.
func (c *Config) IsLocal() bool { return c.App.Env == EnvDevelopment || c.App.Env == EnvTest }

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int32, errs *[]error) int32 {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	i, err := strconv.ParseInt(strings.TrimSpace(value), 10, 32)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: invalid integer %q", key, value))
		return fallback
	}
	return int32(i)
}

func getEnvDuration(key string, fallback time.Duration, errs *[]error) time.Duration {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: invalid duration %q (use e.g. 15m, 168h)", key, value))
		return fallback
	}
	return parsed
}

// getEnvIPList parses a comma-separated list of IP addresses or CIDR ranges.
func getEnvIPList(key string, errs *[]error) []string {
	var list []string
	for _, item := range strings.Split(os.Getenv(key), ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, err := netip.ParsePrefix(item); err != nil {
			if _, err := netip.ParseAddr(item); err != nil {
				*errs = append(*errs, fmt.Errorf("%s: %q is not an IP address or CIDR range", key, item))
				continue
			}
		}
		list = append(list, item)
	}
	return list
}

func getEnvBool(key string, fallback bool, errs *[]error) bool {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: invalid boolean %q", key, value))
		return fallback
	}
	return parsed
}
