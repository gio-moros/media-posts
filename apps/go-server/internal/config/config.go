package config

import (
	"os"
	"strings"
)

const (
	defaultAPIPort    = "3000"
	defaultWorkerPort = "3002"
)

type Config struct {
	APIPort              string
	WorkerPort           string
	FrontendURL          string
	MainURL              string
	BackendURL           string
	DatabaseURL          string
	RedisURL             string
	TemporalAddress      string
	TemporalNS           string
	JWTSecret            string
	UploadDirectory      string
	CloudflareAccountID  string
	CloudflareAccessKey  string
	CloudflareSecretKey  string
	CloudflareBucketName string
	CloudflareBucketURL  string
	NotSecured           bool
	DisableRegistration  bool
	DisallowPlus         bool
	StripePublishableKey string
	AgentAPIKey          string
	MobileAppScheme      string
	ChatbaseToken        string
	AgentMediaSSOKey     string
}

func LoadFromEnv() Config {
	return Config{
		APIPort:              valueOrDefault("PORT", defaultAPIPort),
		WorkerPort:           valueOrDefault("ORCHESTRATOR_PORT", defaultWorkerPort),
		FrontendURL:          os.Getenv("FRONTEND_URL"),
		MainURL:              os.Getenv("MAIN_URL"),
		BackendURL:           os.Getenv("BACKEND_INTERNAL_URL"),
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		RedisURL:             os.Getenv("REDIS_URL"),
		TemporalAddress:      valueOrDefault("TEMPORAL_ADDRESS", "localhost:7233"),
		TemporalNS:           valueOrDefault("TEMPORAL_NAMESPACE", "default"),
		JWTSecret:            os.Getenv("JWT_SECRET"),
		UploadDirectory:      valueOrDefault("UPLOAD_DIRECTORY", "/uploads"),
		CloudflareAccountID:  os.Getenv("CLOUDFLARE_ACCOUNT_ID"),
		CloudflareAccessKey:  os.Getenv("CLOUDFLARE_ACCESS_KEY"),
		CloudflareSecretKey:  os.Getenv("CLOUDFLARE_SECRET_ACCESS_KEY"),
		CloudflareBucketName: os.Getenv("CLOUDFLARE_BUCKETNAME"),
		CloudflareBucketURL:  os.Getenv("CLOUDFLARE_BUCKET_URL"),
		NotSecured:           boolEnv("NOT_SECURED"),
		DisableRegistration:  boolEnv("DISABLE_REGISTRATION"),
		DisallowPlus:         boolEnv("DISALLOW_PLUS"),
		StripePublishableKey: os.Getenv("STRIPE_PUBLISHABLE_KEY"),
		AgentAPIKey:          os.Getenv("AGENT_API_KEY"),
		MobileAppScheme:      os.Getenv("MOBILE_APP_SCHEME"),
		ChatbaseToken:        os.Getenv("CHATBASE_TOKEN"),
		AgentMediaSSOKey:     os.Getenv("AGENT_MEDIA_SSO_KEY"),
	}
}

func (c Config) MissingRequired() []string {
	required := map[string]string{
		"DATABASE_URL": c.DatabaseURL,
		"JWT_SECRET":   c.JWTSecret,
		"REDIS_URL":    c.RedisURL,
	}

	missing := make([]string, 0, len(required))
	for key, value := range required {
		if strings.TrimSpace(value) == "" {
			missing = append(missing, key)
		}
	}

	return missing
}

func valueOrDefault(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}

func boolEnv(key string) bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(key)), "true")
}
