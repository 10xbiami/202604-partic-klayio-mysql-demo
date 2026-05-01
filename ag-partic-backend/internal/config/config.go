package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	APIAddr                  string
	SessionTTL               time.Duration
	TemporalAddress          string
	TemporalNamespace        string
	TemporalTaskQueue        string
	WorkerAPIBaseURL         string
	WorkerAPIToken           string
	VaultAddr                string
	VaultToken               string
	KlaviyoBaseURL           string
	KlaviyoRevision          string
	KlaviyoPageSize          int
	KlaviyoOAuthAuthorizeURL string
	KlaviyoOAuthTokenURL     string
	KlaviyoOAuthClientID     string
	KlaviyoOAuthClientSecret string
	KlaviyoOAuthRedirectURI  string
	KlaviyoOAuthScopes       string
	MySQLBatchSize           int
}

func Load() *Config {
	return &Config{
		APIAddr:                  getEnv("API_ADDR", ":8080"),
		SessionTTL:               time.Duration(intEnv("SESSION_TTL_HOURS", 24)) * time.Hour,
		TemporalAddress:          getEnv("TEMPORAL_ADDRESS", "temporal:7233"),
		TemporalNamespace:        getEnv("TEMPORAL_NAMESPACE", "default"),
		TemporalTaskQueue:        getEnv("TEMPORAL_TASK_QUEUE", "klaviyo-sync"),
		WorkerAPIBaseURL:         getEnv("WORKER_API_BASE_URL", "http://api:8080"),
		WorkerAPIToken:           getEnv("WORKER_API_TOKEN", "dev-worker-token"),
		VaultAddr:                getEnv("VAULT_ADDR", "http://vault:8200"),
		VaultToken:               getEnv("VAULT_TOKEN", "dev-root-token"),
		KlaviyoBaseURL:           getEnv("KLAVIYO_BASE_URL", "https://a.klaviyo.com/api"),
		KlaviyoRevision:          getEnv("KLAVIYO_REVISION", "2024-10-15"),
		KlaviyoPageSize:          intEnv("KLAVIYO_PAGE_SIZE", 100),
		KlaviyoOAuthAuthorizeURL: getEnv("KLAVIYO_OAUTH_AUTHORIZE_URL", "https://www.klaviyo.com/oauth/authorize"),
		KlaviyoOAuthTokenURL:     getEnv("KLAVIYO_OAUTH_TOKEN_URL", "https://a.klaviyo.com/oauth/token"),
		KlaviyoOAuthClientID:     getEnv("KLAVIYO_OAUTH_CLIENT_ID", "cd5d6872-1da5-44ee-890e-f05112247686"),
		KlaviyoOAuthClientSecret: getEnv("KLAVIYO_OAUTH_CLIENT_SECRET", ""),
		KlaviyoOAuthRedirectURI:  getEnv("KLAVIYO_OAUTH_REDIRECT_URI", "http://localhost:8080/api/klaviyo/oauth/callback"),
		KlaviyoOAuthScopes:       getEnv("KLAVIYO_OAUTH_SCOPES", "accounts:read profiles:read"),
		MySQLBatchSize:           intEnv("MYSQL_BATCH_SIZE", 100),
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func intEnv(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
