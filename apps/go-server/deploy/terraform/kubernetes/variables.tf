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
  description = "Kubernetes namespace for the Postiz Go API and worker."
  type        = string
  default     = "postiz-go"
}

variable "create_namespace" {
  description = "Create the namespace from this Terraform module."
  type        = bool
  default     = true
}

variable "app_name" {
  description = "Base name used for Kubernetes resources."
  type        = string
  default     = "postiz-go"
}

variable "image" {
  description = "Container image containing /app/postiz-api and /app/postiz-worker."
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
