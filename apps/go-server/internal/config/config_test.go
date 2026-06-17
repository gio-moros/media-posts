package config

import "testing"

func TestLoadFromEnvUsesPostizDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("ORCHESTRATOR_PORT", "")
	t.Setenv("TEMPORAL_ADDRESS", "")
	t.Setenv("TEMPORAL_NAMESPACE", "")
	t.Setenv("UPLOAD_DIRECTORY", "")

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
	if cfg.UploadDirectory != "/uploads" {
		t.Fatalf("expected default upload directory, got %q", cfg.UploadDirectory)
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

func TestLoadFromEnvReadsStripePublishableKey(t *testing.T) {
	t.Setenv("STRIPE_PUBLISHABLE_KEY", "pk_test_123")

	cfg := LoadFromEnv()

	if cfg.StripePublishableKey != "pk_test_123" {
		t.Fatalf("expected stripe publishable key to be loaded, got %q", cfg.StripePublishableKey)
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

	cfg := LoadFromEnv()

	if cfg.AgentAPIKey != "agent-secret" {
		t.Fatalf("expected agent API key to be loaded, got %q", cfg.AgentAPIKey)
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
