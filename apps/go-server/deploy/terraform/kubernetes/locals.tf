locals {
  namespace           = var.namespace
  runtime_secret_name = var.runtime_secret_name != "" ? var.runtime_secret_name : "${var.app_name}-runtime"

  base_labels = {
    "app.kubernetes.io/name"       = var.app_name
    "app.kubernetes.io/part-of"    = "gomposter"
    "app.kubernetes.io/managed-by" = "terraform"
  }

  api_selector_labels = merge(local.base_labels, {
    "app.kubernetes.io/component" = "api"
  })

  worker_selector_labels = merge(local.base_labels, {
    "app.kubernetes.io/component" = "worker"
  })

  config_data = {
    PORT                      = tostring(var.api_port)
    ORCHESTRATOR_PORT         = tostring(var.worker_port)
    FRONTEND_URL              = var.frontend_url
    MAIN_URL                  = var.main_url
    BACKEND_INTERNAL_URL      = var.backend_internal_url
    TEMPORAL_ADDRESS          = var.temporal_address
    TEMPORAL_NAMESPACE        = var.temporal_namespace
    WORKER_TASK_QUEUES        = join(",", var.worker_task_queues)
    UPLOAD_DIRECTORY          = var.upload_directory
    CLOUDFLARE_BUCKET_URL     = var.cloudflare_bucket_url
    STRIPE_PUBLISHABLE_KEY    = var.stripe_publishable_key
    EMAIL_PROVIDER            = var.email_provider
    EMAIL_FROM_NAME           = var.email_from_name
    EMAIL_FROM_ADDRESS        = var.email_from_address
    EMAIL_HOST                = var.email_host
    EMAIL_PORT                = var.email_port
    EMAIL_SECURE              = tostring(var.email_secure)
    OPENAI_IMAGE_MODEL        = var.openai_image_model
    OPENAI_CHAT_MODEL         = var.openai_chat_model
    TELEGRAM_API_BASE_URL     = var.telegram_api_base_url
    MOLTBOOK_API_BASE_URL     = var.moltbook_api_base_url
    HEYGEN_API_BASE_URL       = var.heygen_api_base_url
    REELFARM_API_BASE_URL     = var.reelfarm_api_base_url
    GITHUB_CLIENT_ID          = var.github_client_id
    YOUTUBE_CLIENT_ID         = var.youtube_client_id
    POSTIZ_OAUTH_AUTH_URL     = var.postiz_oauth_auth_url
    POSTIZ_OAUTH_CLIENT_ID    = var.postiz_oauth_client_id
    POSTIZ_OAUTH_TOKEN_URL    = var.postiz_oauth_token_url
    POSTIZ_OAUTH_USERINFO_URL = var.postiz_oauth_userinfo_url
    MOBILE_APP_SCHEME         = var.mobile_app_scheme
    NOT_SECURED               = tostring(var.not_secured)
    DISABLE_REGISTRATION      = tostring(var.disable_registration)
    DISALLOW_PLUS             = tostring(var.disallow_plus)
  }

  required_secret_keys = toset([
    "DATABASE_URL",
    "REDIS_URL",
    "JWT_SECRET",
  ])

  optional_secret_keys = toset([
    "AGENT_API_KEY",
    "CHATBASE_TOKEN",
    "AGENT_MEDIA_SSO_KEY",
    "CLOUDFLARE_ACCOUNT_ID",
    "CLOUDFLARE_ACCESS_KEY",
    "CLOUDFLARE_SECRET_ACCESS_KEY",
    "CLOUDFLARE_BUCKETNAME",
    "GITHUB_CLIENT_SECRET",
    "NEYNAR_SECRET_KEY",
    "YOUTUBE_CLIENT_SECRET",
    "POSTIZ_OAUTH_CLIENT_SECRET",
    "STRIPE_SECRET_KEY",
    "STRIPE_SIGNING_KEY",
    "EMAIL_USER",
    "EMAIL_PASS",
    "RESEND_API_KEY",
    "OPENAI_API_KEY",
    "TELEGRAM_TOKEN",
  ])

  optional_secret_values = {
    AGENT_API_KEY                = var.agent_api_key
    CHATBASE_TOKEN               = var.chatbase_token
    AGENT_MEDIA_SSO_KEY          = var.agent_media_sso_key
    CLOUDFLARE_ACCOUNT_ID        = var.cloudflare_account_id
    CLOUDFLARE_ACCESS_KEY        = var.cloudflare_access_key
    CLOUDFLARE_SECRET_ACCESS_KEY = var.cloudflare_secret_access_key
    CLOUDFLARE_BUCKETNAME        = var.cloudflare_bucket_name
    GITHUB_CLIENT_SECRET         = var.github_client_secret
    NEYNAR_SECRET_KEY            = var.neynar_secret_key
    YOUTUBE_CLIENT_SECRET        = var.youtube_client_secret
    POSTIZ_OAUTH_CLIENT_SECRET   = var.postiz_oauth_client_secret
    STRIPE_SECRET_KEY            = var.stripe_secret_key
    STRIPE_SIGNING_KEY           = var.stripe_signing_key
    EMAIL_USER                   = var.email_user
    EMAIL_PASS                   = var.email_pass
    RESEND_API_KEY               = var.resend_api_key
    OPENAI_API_KEY               = var.openai_api_key
    TELEGRAM_TOKEN               = var.telegram_token
  }

  created_secret_data = merge(
    {
      DATABASE_URL = var.database_url
      REDIS_URL    = var.redis_url
      JWT_SECRET   = var.jwt_secret
    },
    {
      for key, value in local.optional_secret_values : key => value
      if value != ""
    }
  )
}
