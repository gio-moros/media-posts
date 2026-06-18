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
	WorkerTaskQueues     []string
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
	GitHubClientID       string
	GitHubClientSecret   string
	YouTubeClientID      string
	YouTubeClientSecret  string
	PostizOAuthAuthURL   string
	PostizOAuthClientID  string
	PostizOAuthSecret    string
	PostizOAuthTokenURL  string
	PostizOAuthUserURL   string
	NeynarSecretKey      string
	StripePublishableKey string
	StripeSecretKey      string
	StripeSigningKey     string
	EmailProvider        string
	EmailFromName        string
	EmailFromAddress     string
	EmailHost            string
	EmailPort            string
	EmailSecure          bool
	EmailUser            string
	EmailPass            string
	ResendAPIKey         string
	AgentAPIKey          string
	OpenAIAPIKey         string
	OpenAIImageModel     string
	OpenAIChatModel      string
	TelegramToken        string
	TelegramAPIBaseURL   string
	MoltbookAPIBaseURL   string
	HeyGenAPIBaseURL     string
	ReelFarmAPIBaseURL   string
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
		WorkerTaskQueues:     listEnv("WORKER_TASK_QUEUES", []string{"mock"}),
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
		GitHubClientID:       os.Getenv("GITHUB_CLIENT_ID"),
		GitHubClientSecret:   os.Getenv("GITHUB_CLIENT_SECRET"),
		YouTubeClientID:      os.Getenv("YOUTUBE_CLIENT_ID"),
		YouTubeClientSecret:  os.Getenv("YOUTUBE_CLIENT_SECRET"),
		PostizOAuthAuthURL:   os.Getenv("POSTIZ_OAUTH_AUTH_URL"),
		PostizOAuthClientID:  os.Getenv("POSTIZ_OAUTH_CLIENT_ID"),
		PostizOAuthSecret:    os.Getenv("POSTIZ_OAUTH_CLIENT_SECRET"),
		PostizOAuthTokenURL:  os.Getenv("POSTIZ_OAUTH_TOKEN_URL"),
		PostizOAuthUserURL:   os.Getenv("POSTIZ_OAUTH_USERINFO_URL"),
		NeynarSecretKey:      os.Getenv("NEYNAR_SECRET_KEY"),
		StripePublishableKey: os.Getenv("STRIPE_PUBLISHABLE_KEY"),
		StripeSecretKey:      os.Getenv("STRIPE_SECRET_KEY"),
		StripeSigningKey:     os.Getenv("STRIPE_SIGNING_KEY"),
		EmailProvider:        os.Getenv("EMAIL_PROVIDER"),
		EmailFromName:        os.Getenv("EMAIL_FROM_NAME"),
		EmailFromAddress:     os.Getenv("EMAIL_FROM_ADDRESS"),
		EmailHost:            os.Getenv("EMAIL_HOST"),
		EmailPort:            os.Getenv("EMAIL_PORT"),
		EmailSecure:          boolEnv("EMAIL_SECURE"),
		EmailUser:            os.Getenv("EMAIL_USER"),
		EmailPass:            os.Getenv("EMAIL_PASS"),
		ResendAPIKey:         os.Getenv("RESEND_API_KEY"),
		AgentAPIKey:          os.Getenv("AGENT_API_KEY"),
		OpenAIAPIKey:         os.Getenv("OPENAI_API_KEY"),
		OpenAIImageModel:     valueOrDefault("OPENAI_IMAGE_MODEL", "gpt-image-1"),
		OpenAIChatModel:      valueOrDefault("OPENAI_CHAT_MODEL", "gpt-4.1"),
		TelegramToken:        os.Getenv("TELEGRAM_TOKEN"),
		TelegramAPIBaseURL:   valueOrDefault("TELEGRAM_API_BASE_URL", "https://api.telegram.org"),
		MoltbookAPIBaseURL:   valueOrDefault("MOLTBOOK_API_BASE_URL", "https://www.moltbook.com/api/v1"),
		HeyGenAPIBaseURL:     valueOrDefault("HEYGEN_API_BASE_URL", "https://api.heygen.com"),
		ReelFarmAPIBaseURL:   valueOrDefault("REELFARM_API_BASE_URL", "https://reel.farm/api/v1"),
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

func listEnv(key string, fallback []string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return append([]string(nil), fallback...)
	}

	values := strings.Split(raw, ",")
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	if len(result) == 0 {
		return append([]string(nil), fallback...)
	}
	return result
}
