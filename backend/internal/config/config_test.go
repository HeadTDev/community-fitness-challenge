package config_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/HeadTDev/fitchallenge/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// configKeys are cleared before each case so the host or container environment can't leak in.
var configKeys = []string{
	"APP_ENV", "ENABLE_DEV_AUTH", "JWT_SECRET", "JWT_ACCESS_TOKEN_TTL", "JWT_REFRESH_TOKEN_TTL",
	"DB_MAX_CONNS", "DB_MIN_CONNS", "API_READ_TIMEOUT", "TRUSTED_PROXIES",
}

func setEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range configKeys {
		t.Setenv(k, "") // registers restore on cleanup
		require.NoError(t, os.Unsetenv(k))
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
}

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
		check   func(t *testing.T, cfg *config.Config)
	}{
		{
			name: "defaults are development without dev auth",
			check: func(t *testing.T, cfg *config.Config) {
				assert.Equal(t, config.EnvDevelopment, cfg.App.Env)
				assert.False(t, cfg.App.EnableDevAuth)
				assert.Equal(t, 15*time.Minute, cfg.JWT.AccessTTL)
				assert.Equal(t, 7*24*time.Hour, cfg.JWT.RefreshTTL)
			},
		},
		{
			name: "APP_ENV is case-insensitive",
			env:  map[string]string{"APP_ENV": " Production "},
			check: func(t *testing.T, cfg *config.Config) {
				assert.True(t, cfg.IsProduction())
				assert.False(t, cfg.IsLocal())
			},
		},
		{
			name: "TTLs come from the environment",
			env:  map[string]string{"JWT_ACCESS_TOKEN_TTL": "5m", "JWT_REFRESH_TOKEN_TTL": "720h"},
			check: func(t *testing.T, cfg *config.Config) {
				assert.Equal(t, 5*time.Minute, cfg.JWT.AccessTTL)
				assert.Equal(t, 720*time.Hour, cfg.JWT.RefreshTTL)
			},
		},
		{
			name: "dev auth can be enabled outside production",
			env:  map[string]string{"APP_ENV": "staging", "ENABLE_DEV_AUTH": "true"},
			check: func(t *testing.T, cfg *config.Config) {
				assert.True(t, cfg.App.EnableDevAuth)
			},
		},
		{
			name: "no trusted proxies by default",
			check: func(t *testing.T, cfg *config.Config) {
				assert.Empty(t, cfg.App.TrustedProxies)
			},
		},
		{
			name: "trusted proxies accept IPs and CIDRs",
			env:  map[string]string{"TRUSTED_PROXIES": " 172.28.10.10, 10.0.0.0/8,,fd00::/8 "},
			check: func(t *testing.T, cfg *config.Config) {
				assert.Equal(t, []string{"172.28.10.10", "10.0.0.0/8", "fd00::/8"}, cfg.App.TrustedProxies)
			},
		},
		{name: "trusted proxy hostname", env: map[string]string{"TRUSTED_PROXIES": "nginx"}, wantErr: "TRUSTED_PROXIES"},
		{name: "unknown APP_ENV", env: map[string]string{"APP_ENV": "prod"}, wantErr: "APP_ENV"},
		{name: "empty APP_ENV", env: map[string]string{"APP_ENV": ""}, wantErr: "APP_ENV"},
		{name: "dev auth in production", env: map[string]string{"APP_ENV": "production", "ENABLE_DEV_AUTH": "true"}, wantErr: "ENABLE_DEV_AUTH"},
		{name: "malformed boolean", env: map[string]string{"ENABLE_DEV_AUTH": "yes please"}, wantErr: "ENABLE_DEV_AUTH"},
		{name: "duration without unit", env: map[string]string{"JWT_ACCESS_TOKEN_TTL": "15"}, wantErr: "JWT_ACCESS_TOKEN_TTL"},
		{name: "non-positive TTL", env: map[string]string{"JWT_REFRESH_TOKEN_TTL": "-1h"}, wantErr: "must be positive"},
		{name: "malformed integer", env: map[string]string{"DB_MAX_CONNS": "ten"}, wantErr: "DB_MAX_CONNS"},
		{name: "malformed server timeout", env: map[string]string{"API_READ_TIMEOUT": "soon"}, wantErr: "API_READ_TIMEOUT"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setEnv(t, tt.env)

			cfg, err := config.LoadConfig()

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Nil(t, cfg)
				return
			}
			require.NoError(t, err)
			tt.check(t, cfg)
		})
	}
}

func TestRequireJWTSecret(t *testing.T) {
	strong := strings.Repeat("k", config.MinJWTSecretBytes)

	tests := []struct {
		name    string
		appEnv  string
		secret  string
		wantErr bool
	}{
		{name: "development without secret gets an ephemeral one", appEnv: config.EnvDevelopment},
		{name: "test without secret gets an ephemeral one", appEnv: config.EnvTest},
		{name: "production without secret", appEnv: config.EnvProduction, wantErr: true},
		{name: "staging without secret", appEnv: config.EnvStaging, wantErr: true},
		{name: "short secret in staging", appEnv: config.EnvStaging, secret: "fitchallenge_super_secret_key", wantErr: true},
		{name: "short secret in development", appEnv: config.EnvDevelopment, secret: "super_secret", wantErr: true},
		{name: "strong secret in production", appEnv: config.EnvProduction, secret: strong},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.App.Env = tt.appEnv
			cfg.JWT.Secret = tt.secret

			err := cfg.RequireJWTSecret()

			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.GreaterOrEqual(t, len(cfg.JWT.Secret), config.MinJWTSecretBytes)
			if tt.secret != "" {
				assert.Equal(t, tt.secret, cfg.JWT.Secret)
			}
		})
	}
}

func TestRequireJWTSecret_EphemeralSecretsDiffer(t *testing.T) {
	a, b := &config.Config{}, &config.Config{}
	a.App.Env, b.App.Env = config.EnvDevelopment, config.EnvDevelopment

	require.NoError(t, a.RequireJWTSecret())
	require.NoError(t, b.RequireJWTSecret())
	assert.NotEqual(t, a.JWT.Secret, b.JWT.Secret)
}
