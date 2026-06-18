package config

import "testing"

func TestLoadFromEnvUsesPostizDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("ORCHESTRATOR_PORT", "")
	t.Setenv("TEMPORAL_ADDRESS", "")
	t.Setenv("TEMPORAL_NAMESPACE", "")
	t.Setenv("WORKER_TASK_QUEUES", "")
	t.Setenv("UPLOAD_DIRECTORY", "")
	t.Setenv("OPENAI_IMAGE_MODEL", "")
	t.Setenv("OPENAI_CHAT_MODEL", "")
	t.Setenv("TELEGRAM_API_BASE_URL", "")
	t.Setenv("MOLTBOOK_API_BASE_URL", "")
	t.Setenv("HEYGEN_API_BASE_URL", "")
	t.Setenv("REELFARM_API_BASE_URL", "")

	cfg := LoadFromEnv()

	if cfg.APIPort != defaultAPIPort {
		t.Fatalf("expected default API port %q, got %q", defaultAPIPort, cfg.APIPort)
	}
	if cfg.WorkerPort != defaultWorkerPort {
		t.Fatalf("expected default worker port %q, got %q", defaultWorkerPort, cfg.WorkerPort)
	}
	if cfg.TemporalAddress != "localhost:7233" {
		t.Fatalf("expected default Temporal address, got %q", cfg.TemporalAddress)
	}
	if cfg.TemporalNS != "default" {
		t.Fatalf("expected default Temporal namespace, got %q", cfg.TemporalNS)
	}
	if len(cfg.WorkerTaskQueues) != 1 || cfg.WorkerTaskQueues[0] != "mock" {
		t.Fatalf("expected default worker task queues [mock], got %#v", cfg.WorkerTaskQueues)
	}
	if cfg.UploadDirectory != "/uploads" {
		t.Fatalf("expected default upload directory, got %q", cfg.UploadDirectory)
	}
	if cfg.OpenAIImageModel != "gpt-image-1" {
		t.Fatalf("expected default OpenAI image model, got %q", cfg.OpenAIImageModel)
	}
	if cfg.OpenAIChatModel != "gpt-4.1" {
		t.Fatalf("expected default OpenAI chat model, got %q", cfg.OpenAIChatModel)
	}
	if cfg.TelegramAPIBaseURL != "https://api.telegram.org" {
		t.Fatalf("expected default Telegram API base URL, got %q", cfg.TelegramAPIBaseURL)
	}
	if cfg.MoltbookAPIBaseURL != "https://www.moltbook.com/api/v1" {
		t.Fatalf("expected default Moltbook API base URL, got %q", cfg.MoltbookAPIBaseURL)
	}
	if cfg.HeyGenAPIBaseURL != "https://api.heygen.com" {
		t.Fatalf("expected default HeyGen API base URL, got %q", cfg.HeyGenAPIBaseURL)
	}
	if cfg.ReelFarmAPIBaseURL != "https://reel.farm/api/v1" {
		t.Fatalf("expected default Reel.Farm API base URL, got %q", cfg.ReelFarmAPIBaseURL)
	}
}

func TestLoadFromEnvReadsWorkerTaskQueues(t *testing.T) {
	t.Setenv("WORKER_TASK_QUEUES", "mock, x, mock, linkedin-page, ")

	cfg := LoadFromEnv()

	expected := []string{"mock", "x", "linkedin-page"}
	if len(cfg.WorkerTaskQueues) != len(expected) {
		t.Fatalf("expected worker task queues %#v, got %#v", expected, cfg.WorkerTaskQueues)
	}
	for index := range expected {
		if cfg.WorkerTaskQueues[index] != expected[index] {
			t.Fatalf("expected worker task queues %#v, got %#v", expected, cfg.WorkerTaskQueues)
		}
	}
}

func TestMissingRequiredReturnsRequiredRuntimeSecrets(t *testing.T) {
	cfg := Config{}

	missing := cfg.MissingRequired()
	expected := map[string]bool{
		"DATABASE_URL": true,
		"JWT_SECRET":   true,
		"REDIS_URL":    true,
	}

	if len(missing) != len(expected) {
		t.Fatalf("expected %d missing keys, got %d: %v", len(expected), len(missing), missing)
	}

	for _, key := range missing {
		if !expected[key] {
			t.Fatalf("unexpected missing key %q", key)
		}
	}
}

func TestLoadFromEnvReadsNotSecuredFlag(t *testing.T) {
	t.Setenv("NOT_SECURED", "true")

	cfg := LoadFromEnv()

	if !cfg.NotSecured {
		t.Fatal("expected NOT_SECURED=true to enable non-secured mode")
	}
}

func TestLoadFromEnvReadsAuthRegistrationFlags(t *testing.T) {
	t.Setenv("DISABLE_REGISTRATION", "true")
	t.Setenv("DISALLOW_PLUS", "true")

	cfg := LoadFromEnv()

	if !cfg.DisableRegistration {
		t.Fatal("expected DISABLE_REGISTRATION=true to be loaded")
	}
	if !cfg.DisallowPlus {
		t.Fatal("expected DISALLOW_PLUS=true to be loaded")
	}
}

func TestLoadFromEnvReadsAuthOAuthConfig(t *testing.T) {
	t.Setenv("GITHUB_CLIENT_ID", "github-client")
	t.Setenv("GITHUB_CLIENT_SECRET", "github-secret")
	t.Setenv("YOUTUBE_CLIENT_ID", "youtube-client")
	t.Setenv("YOUTUBE_CLIENT_SECRET", "youtube-secret")
	t.Setenv("POSTIZ_OAUTH_AUTH_URL", "https://idp.example/authorize")
	t.Setenv("POSTIZ_OAUTH_CLIENT_ID", "generic-client")
	t.Setenv("POSTIZ_OAUTH_CLIENT_SECRET", "generic-secret")
	t.Setenv("POSTIZ_OAUTH_TOKEN_URL", "https://idp.example/token")
	t.Setenv("POSTIZ_OAUTH_USERINFO_URL", "https://idp.example/userinfo")
	t.Setenv("NEYNAR_SECRET_KEY", "neynar-secret")

	cfg := LoadFromEnv()

	if cfg.GitHubClientID != "github-client" || cfg.GitHubClientSecret != "github-secret" {
		t.Fatalf("expected GitHub OAuth config to be loaded, got %#v", cfg)
	}
	if cfg.YouTubeClientID != "youtube-client" || cfg.YouTubeClientSecret != "youtube-secret" {
		t.Fatalf("expected YouTube OAuth config to be loaded, got %#v", cfg)
	}
	if cfg.PostizOAuthAuthURL != "https://idp.example/authorize" ||
		cfg.PostizOAuthClientID != "generic-client" ||
		cfg.PostizOAuthSecret != "generic-secret" ||
		cfg.PostizOAuthTokenURL != "https://idp.example/token" ||
		cfg.PostizOAuthUserURL != "https://idp.example/userinfo" {
		t.Fatalf("expected generic OAuth config to be loaded, got %#v", cfg)
	}
	if cfg.NeynarSecretKey != "neynar-secret" {
		t.Fatalf("expected Neynar secret key to be loaded, got %q", cfg.NeynarSecretKey)
	}
}

func TestLoadFromEnvReadsStripePublishableKey(t *testing.T) {
	t.Setenv("STRIPE_PUBLISHABLE_KEY", "pk_test_123")
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_123")
	t.Setenv("STRIPE_SIGNING_KEY", "whsec_123")

	cfg := LoadFromEnv()

	if cfg.StripePublishableKey != "pk_test_123" {
		t.Fatalf("expected stripe publishable key to be loaded, got %q", cfg.StripePublishableKey)
	}
	if cfg.StripeSecretKey != "sk_test_123" {
		t.Fatalf("expected stripe secret key to be loaded, got %q", cfg.StripeSecretKey)
	}
	if cfg.StripeSigningKey != "whsec_123" {
		t.Fatalf("expected stripe signing key to be loaded, got %q", cfg.StripeSigningKey)
	}
}

func TestLoadFromEnvReadsProviderRuntimeConfig(t *testing.T) {
	t.Setenv("TELEGRAM_TOKEN", "telegram-token")
	t.Setenv("TELEGRAM_API_BASE_URL", "https://telegram.local")
	t.Setenv("MOLTBOOK_API_BASE_URL", "https://moltbook.local/api/v1")
	t.Setenv("HEYGEN_API_BASE_URL", "https://heygen.local")
	t.Setenv("REELFARM_API_BASE_URL", "https://reelfarm.local/api/v1")

	cfg := LoadFromEnv()

	if cfg.TelegramToken != "telegram-token" {
		t.Fatalf("expected Telegram token to be loaded, got %q", cfg.TelegramToken)
	}
	if cfg.TelegramAPIBaseURL != "https://telegram.local" {
		t.Fatalf("expected Telegram API base URL to be loaded, got %q", cfg.TelegramAPIBaseURL)
	}
	if cfg.MoltbookAPIBaseURL != "https://moltbook.local/api/v1" {
		t.Fatalf("expected Moltbook API base URL to be loaded, got %q", cfg.MoltbookAPIBaseURL)
	}
	if cfg.HeyGenAPIBaseURL != "https://heygen.local" {
		t.Fatalf("expected HeyGen API base URL to be loaded, got %q", cfg.HeyGenAPIBaseURL)
	}
	if cfg.ReelFarmAPIBaseURL != "https://reelfarm.local/api/v1" {
		t.Fatalf("expected Reel.Farm API base URL to be loaded, got %q", cfg.ReelFarmAPIBaseURL)
	}
}

func TestLoadFromEnvReadsEmailConfig(t *testing.T) {
	t.Setenv("EMAIL_PROVIDER", "resend")
	t.Setenv("EMAIL_FROM_NAME", "Gomposter")
	t.Setenv("EMAIL_FROM_ADDRESS", "hello@example.com")
	t.Setenv("EMAIL_HOST", "smtp.example.com")
	t.Setenv("EMAIL_PORT", "465")
	t.Setenv("EMAIL_SECURE", "true")
	t.Setenv("EMAIL_USER", "smtp-user")
	t.Setenv("EMAIL_PASS", "smtp-pass")
	t.Setenv("RESEND_API_KEY", "re_test")

	cfg := LoadFromEnv()

	if cfg.EmailProvider != "resend" ||
		cfg.EmailFromName != "Gomposter" ||
		cfg.EmailFromAddress != "hello@example.com" ||
		cfg.EmailHost != "smtp.example.com" ||
		cfg.EmailPort != "465" ||
		!cfg.EmailSecure ||
		cfg.EmailUser != "smtp-user" ||
		cfg.EmailPass != "smtp-pass" ||
		cfg.ResendAPIKey != "re_test" {
		t.Fatalf("expected email config to be loaded, got %#v", cfg)
	}
}

func TestLoadFromEnvReadsCloudflareBucketURL(t *testing.T) {
	t.Setenv("CLOUDFLARE_BUCKET_URL", "https://bucket.local")

	cfg := LoadFromEnv()

	if cfg.CloudflareBucketURL != "https://bucket.local" {
		t.Fatalf("expected cloudflare bucket URL to be loaded, got %q", cfg.CloudflareBucketURL)
	}
}

func TestLoadFromEnvReadsCloudflareR2MultipartConfig(t *testing.T) {
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "account_1")
	t.Setenv("CLOUDFLARE_ACCESS_KEY", "access_1")
	t.Setenv("CLOUDFLARE_SECRET_ACCESS_KEY", "secret_1")
	t.Setenv("CLOUDFLARE_BUCKETNAME", "postiz-media")

	cfg := LoadFromEnv()

	if cfg.CloudflareAccountID != "account_1" {
		t.Fatalf("expected cloudflare account id to be loaded, got %q", cfg.CloudflareAccountID)
	}
	if cfg.CloudflareAccessKey != "access_1" {
		t.Fatalf("expected cloudflare access key to be loaded, got %q", cfg.CloudflareAccessKey)
	}
	if cfg.CloudflareSecretKey != "secret_1" {
		t.Fatalf("expected cloudflare secret key to be loaded, got %q", cfg.CloudflareSecretKey)
	}
	if cfg.CloudflareBucketName != "postiz-media" {
		t.Fatalf("expected cloudflare bucket name to be loaded, got %q", cfg.CloudflareBucketName)
	}
}

func TestLoadFromEnvReadsAgentAPIKey(t *testing.T) {
	t.Setenv("AGENT_API_KEY", "agent-secret")
	t.Setenv("OPENAI_API_KEY", "openai-secret")
	t.Setenv("OPENAI_IMAGE_MODEL", "gpt-image-1")
	t.Setenv("OPENAI_CHAT_MODEL", "gpt-4.1-mini")

	cfg := LoadFromEnv()

	if cfg.AgentAPIKey != "agent-secret" {
		t.Fatalf("expected agent API key to be loaded, got %q", cfg.AgentAPIKey)
	}
	if cfg.OpenAIAPIKey != "openai-secret" {
		t.Fatalf("expected OpenAI API key to be loaded, got %q", cfg.OpenAIAPIKey)
	}
	if cfg.OpenAIImageModel != "gpt-image-1" {
		t.Fatalf("expected OpenAI image model to be loaded, got %q", cfg.OpenAIImageModel)
	}
	if cfg.OpenAIChatModel != "gpt-4.1-mini" {
		t.Fatalf("expected OpenAI chat model to be loaded, got %q", cfg.OpenAIChatModel)
	}
}

func TestLoadFromEnvReadsMobileAppScheme(t *testing.T) {
	t.Setenv("MOBILE_APP_SCHEME", "postiz-dev://auth/callback")

	cfg := LoadFromEnv()

	if cfg.MobileAppScheme != "postiz-dev://auth/callback" {
		t.Fatalf("expected mobile app scheme to be loaded, got %q", cfg.MobileAppScheme)
	}
}

func TestLoadFromEnvReadsUserSSOSecrets(t *testing.T) {
	t.Setenv("CHATBASE_TOKEN", "chatbase-secret")
	t.Setenv("AGENT_MEDIA_SSO_KEY", "agent-media-secret")

	cfg := LoadFromEnv()

	if cfg.ChatbaseToken != "chatbase-secret" {
		t.Fatalf("expected chatbase token to be loaded, got %q", cfg.ChatbaseToken)
	}
	if cfg.AgentMediaSSOKey != "agent-media-secret" {
		t.Fatalf("expected agent media sso key to be loaded, got %q", cfg.AgentMediaSSOKey)
	}
}
