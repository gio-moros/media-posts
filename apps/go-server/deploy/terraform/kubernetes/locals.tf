locals {
  namespace           = var.namespace
  runtime_secret_name = var.runtime_secret_name != "" ? var.runtime_secret_name : "${var.app_name}-runtime"

  base_labels = {
    "app.kubernetes.io/name"       = var.app_name
    "app.kubernetes.io/part-of"    = "postiz"
    "app.kubernetes.io/managed-by" = "terraform"
  }

  api_selector_labels = merge(local.base_labels, {
    "app.kubernetes.io/component" = "api"
  })

  worker_selector_labels = merge(local.base_labels, {
    "app.kubernetes.io/component" = "worker"
  })

  config_data = {
    PORT                   = tostring(var.api_port)
    ORCHESTRATOR_PORT      = tostring(var.worker_port)
    FRONTEND_URL           = var.frontend_url
    MAIN_URL               = var.main_url
    BACKEND_INTERNAL_URL   = var.backend_internal_url
    TEMPORAL_ADDRESS       = var.temporal_address
    TEMPORAL_NAMESPACE     = var.temporal_namespace
    UPLOAD_DIRECTORY       = var.upload_directory
    CLOUDFLARE_BUCKET_URL  = var.cloudflare_bucket_url
    STRIPE_PUBLISHABLE_KEY = var.stripe_publishable_key
    MOBILE_APP_SCHEME      = var.mobile_app_scheme
    NOT_SECURED            = tostring(var.not_secured)
    DISABLE_REGISTRATION   = tostring(var.disable_registration)
    DISALLOW_PLUS          = tostring(var.disallow_plus)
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
  ])

  optional_secret_values = {
    AGENT_API_KEY                = var.agent_api_key
    CHATBASE_TOKEN               = var.chatbase_token
    AGENT_MEDIA_SSO_KEY          = var.agent_media_sso_key
    CLOUDFLARE_ACCOUNT_ID        = var.cloudflare_account_id
    CLOUDFLARE_ACCESS_KEY        = var.cloudflare_access_key
    CLOUDFLARE_SECRET_ACCESS_KEY = var.cloudflare_secret_access_key
    CLOUDFLARE_BUCKETNAME        = var.cloudflare_bucket_name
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
