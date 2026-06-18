variable "kubeconfig_path" {
  description = "Path to the kubeconfig used by the Kubernetes provider. Leave null to use the provider default."
  type        = string
  default     = null
}

variable "kubeconfig_context" {
  description = "Kubeconfig context used by the Kubernetes provider. Leave null to use the current context."
  type        = string
  default     = null
}

variable "namespace" {
  description = "Kubernetes namespace for the Gomposter Go API and worker."
  type        = string
  default     = "gomposter-go"
}

variable "create_namespace" {
  description = "Create the namespace from this Terraform module."
  type        = bool
  default     = true
}

variable "app_name" {
  description = "Base name used for Kubernetes resources."
  type        = string
  default     = "gomposter-go"
}

variable "image" {
  description = "Container image containing /app/gomposter-api and /app/gomposter-worker."
  type        = string
}

variable "image_pull_policy" {
  description = "Kubernetes imagePullPolicy for API and worker containers."
  type        = string
  default     = "IfNotPresent"
}

variable "image_pull_secret_name" {
  description = "Optional image pull secret name."
  type        = string
  default     = ""
}

variable "runtime_secret_name" {
  description = "Name of the Kubernetes Secret containing DATABASE_URL, REDIS_URL, JWT_SECRET, and optional runtime secrets."
  type        = string
  default     = ""
}

variable "create_runtime_secret" {
  description = "Create the runtime secret from Terraform variables. Prefer false in production because secret values are stored in Terraform state."
  type        = bool
  default     = false
}

variable "database_url" {
  description = "PostgreSQL connection string used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "redis_url" {
  description = "Redis connection string used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "jwt_secret" {
  description = "JWT secret used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "agent_api_key" {
  description = "Optional public agent API key used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "chatbase_token" {
  description = "Optional Chatbase SSO signing secret used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "agent_media_sso_key" {
  description = "Optional Agent Media SSO signing secret used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "cloudflare_account_id" {
  description = "Optional Cloudflare account ID for R2 multipart uploads, used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "cloudflare_access_key" {
  description = "Optional Cloudflare R2 access key, used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "cloudflare_secret_access_key" {
  description = "Optional Cloudflare R2 secret access key, used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "cloudflare_bucket_name" {
  description = "Optional Cloudflare R2 bucket name, used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "neynar_secret_key" {
  description = "Optional Neynar API key for Farcaster auth, used only when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "api_port" {
  description = "Container port used by cmd/api."
  type        = number
  default     = 3000
}

variable "worker_port" {
  description = "Compatibility port value exposed to cmd/worker through ORCHESTRATOR_PORT."
  type        = number
  default     = 3002
}

variable "service_port" {
  description = "Cluster service port for API traffic."
  type        = number
  default     = 80
}

variable "api_replicas" {
  description = "Initial API replica count."
  type        = number
  default     = 2
}

variable "worker_replicas" {
  description = "Initial worker replica count."
  type        = number
  default     = 1
}

variable "worker_task_queues" {
  description = "Provider activity task queues registered by cmd/worker. Values follow Gomposter provider prefixes, e.g. mock, x, linkedin."
  type        = list(string)
  default     = ["mock"]
}

variable "api_resources" {
  description = "Kubernetes CPU/memory requests and limits for API pods."
  type = object({
    requests = map(string)
    limits   = map(string)
  })
  default = {
    requests = {
      cpu    = "250m"
      memory = "256Mi"
    }
    limits = {
      cpu    = "1000m"
      memory = "768Mi"
    }
  }
}

variable "worker_resources" {
  description = "Kubernetes CPU/memory requests and limits for worker pods."
  type = object({
    requests = map(string)
    limits   = map(string)
  })
  default = {
    requests = {
      cpu    = "250m"
      memory = "256Mi"
    }
    limits = {
      cpu    = "1000m"
      memory = "768Mi"
    }
  }
}

variable "frontend_url" {
  description = "FRONTEND_URL used for cookie domains and absolute links."
  type        = string
  default     = ""
}

variable "main_url" {
  description = "MAIN_URL runtime setting."
  type        = string
  default     = ""
}

variable "backend_internal_url" {
  description = "BACKEND_INTERNAL_URL runtime setting."
  type        = string
  default     = ""
}

variable "temporal_address" {
  description = "Temporal frontend host:port."
  type        = string
  default     = "temporal-frontend.temporal.svc.cluster.local:7233"
}

variable "temporal_namespace" {
  description = "Temporal namespace used by API workflow starter and worker."
  type        = string
  default     = "default"
}

variable "upload_directory" {
  description = "Upload directory inside the API container."
  type        = string
  default     = "/uploads"
}

variable "cloudflare_bucket_url" {
  description = "Optional CLOUDFLARE_BUCKET_URL for externally hosted media."
  type        = string
  default     = ""
}

variable "stripe_publishable_key" {
  description = "Optional STRIPE_PUBLISHABLE_KEY."
  type        = string
  default     = ""
}

variable "stripe_secret_key" {
  description = "Optional STRIPE_SECRET_KEY used to create checkout and billing portal sessions when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "stripe_signing_key" {
  description = "Optional STRIPE_SIGNING_KEY used to verify Stripe webhook signatures when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "email_provider" {
  description = "Optional EMAIL_PROVIDER. Supported values are resend and nodemailer."
  type        = string
  default     = ""
}

variable "email_from_name" {
  description = "Optional EMAIL_FROM_NAME used by email delivery providers."
  type        = string
  default     = ""
}

variable "email_from_address" {
  description = "Optional EMAIL_FROM_ADDRESS used by email delivery providers."
  type        = string
  default     = ""
}

variable "email_host" {
  description = "Optional EMAIL_HOST for nodemailer-compatible SMTP delivery."
  type        = string
  default     = ""
}

variable "email_port" {
  description = "Optional EMAIL_PORT for nodemailer-compatible SMTP delivery."
  type        = string
  default     = ""
}

variable "email_secure" {
  description = "Set EMAIL_SECURE=true for implicit TLS SMTP delivery."
  type        = bool
  default     = false
}

variable "email_user" {
  description = "Optional EMAIL_USER for SMTP delivery when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "email_pass" {
  description = "Optional EMAIL_PASS for SMTP delivery when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "resend_api_key" {
  description = "Optional RESEND_API_KEY for Resend email delivery when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "openai_api_key" {
  description = "Optional OPENAI_API_KEY for live Copilot runtime, autopost copy generation, and image generation when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "openai_image_model" {
  description = "OPENAI_IMAGE_MODEL used for live image generation."
  type        = string
  default     = "gpt-image-1"
}

variable "openai_chat_model" {
  description = "OPENAI_CHAT_MODEL used for live Copilot chat, agent runtime completions, and autopost copy generation."
  type        = string
  default     = "gpt-4.1"
}

variable "telegram_token" {
  description = "Optional TELEGRAM_TOKEN used for live Telegram connect update lookups when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "telegram_api_base_url" {
  description = "TELEGRAM_API_BASE_URL used for live Telegram Bot API calls."
  type        = string
  default     = "https://api.telegram.org"
}

variable "moltbook_api_base_url" {
  description = "MOLTBOOK_API_BASE_URL used for live Moltbook provider calls."
  type        = string
  default     = "https://www.moltbook.com/api/v1"
}

variable "heygen_api_base_url" {
  description = "HEYGEN_API_BASE_URL used for live HeyGen third-party API calls."
  type        = string
  default     = "https://api.heygen.com"
}

variable "reelfarm_api_base_url" {
  description = "REELFARM_API_BASE_URL used for live Reel.Farm third-party API calls."
  type        = string
  default     = "https://reel.farm/api/v1"
}

variable "github_client_id" {
  description = "Optional GITHUB_CLIENT_ID for auth OAuth link generation."
  type        = string
  default     = ""
}

variable "github_client_secret" {
  description = "Optional GITHUB_CLIENT_SECRET for future GitHub auth token exchange when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "youtube_client_id" {
  description = "Optional YOUTUBE_CLIENT_ID for Google auth OAuth link generation."
  type        = string
  default     = ""
}

variable "youtube_client_secret" {
  description = "Optional YOUTUBE_CLIENT_SECRET for future Google auth token exchange when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "postiz_oauth_auth_url" {
  description = "Optional POSTIZ_OAUTH_AUTH_URL for generic auth OAuth link generation."
  type        = string
  default     = ""
}

variable "postiz_oauth_client_id" {
  description = "Optional POSTIZ_OAUTH_CLIENT_ID for generic auth OAuth link generation."
  type        = string
  default     = ""
}

variable "postiz_oauth_client_secret" {
  description = "Optional POSTIZ_OAUTH_CLIENT_SECRET for generic auth OAuth token exchange when create_runtime_secret is true."
  type        = string
  default     = ""
  sensitive   = true
}

variable "postiz_oauth_token_url" {
  description = "Optional POSTIZ_OAUTH_TOKEN_URL for generic auth OAuth token exchange."
  type        = string
  default     = ""
}

variable "postiz_oauth_userinfo_url" {
  description = "Optional POSTIZ_OAUTH_USERINFO_URL for generic auth OAuth userinfo lookup."
  type        = string
  default     = ""
}

variable "mobile_app_scheme" {
  description = "Optional MOBILE_APP_SCHEME for OAuth mobile callback redirects."
  type        = string
  default     = ""
}

variable "not_secured" {
  description = "Set NOT_SECURED=true for non-production local clusters."
  type        = bool
  default     = false
}

variable "disable_registration" {
  description = "Set DISABLE_REGISTRATION=true."
  type        = bool
  default     = false
}

variable "disallow_plus" {
  description = "Set DISALLOW_PLUS=true."
  type        = bool
  default     = false
}

variable "api_hpa_enabled" {
  description = "Enable HorizontalPodAutoscaler for API pods."
  type        = bool
  default     = true
}

variable "api_hpa_min_replicas" {
  description = "Minimum API HPA replicas."
  type        = number
  default     = 2
}

variable "api_hpa_max_replicas" {
  description = "Maximum API HPA replicas."
  type        = number
  default     = 10
}

variable "api_hpa_cpu_average_utilization" {
  description = "Target average CPU utilization for API HPA."
  type        = number
  default     = 70
}

variable "api_pdb_min_available" {
  description = "PodDisruptionBudget minAvailable for API pods."
  type        = string
  default     = "1"
}

variable "worker_pdb_min_available" {
  description = "PodDisruptionBudget minAvailable for worker pods."
  type        = string
  default     = "1"
}

variable "ingress_enabled" {
  description = "Create an Ingress for the API service."
  type        = bool
  default     = false
}

variable "ingress_host" {
  description = "Host name used by the API Ingress."
  type        = string
  default     = ""
}

variable "ingress_class_name" {
  description = "Optional ingressClassName."
  type        = string
  default     = ""
}

variable "ingress_tls_secret_name" {
  description = "Optional TLS secret name for the API Ingress."
  type        = string
  default     = ""
}

variable "ingress_annotations" {
  description = "Annotations applied to the API Ingress."
  type        = map(string)
  default     = {}
}
