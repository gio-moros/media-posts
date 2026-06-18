resource "kubernetes_namespace_v1" "this" {
  count = var.create_namespace ? 1 : 0

  metadata {
    name = local.namespace
    labels = merge(local.base_labels, {
      "app.kubernetes.io/component" = "namespace"
    })
  }
}

resource "kubernetes_secret_v1" "runtime" {
  count = var.create_runtime_secret ? 1 : 0

  metadata {
    name      = local.runtime_secret_name
    namespace = local.namespace
    labels = merge(local.base_labels, {
      "app.kubernetes.io/component" = "runtime-secret"
    })
  }

  type = "Opaque"
  data = local.created_secret_data

  depends_on = [kubernetes_namespace_v1.this]
}

resource "kubernetes_config_map_v1" "runtime" {
  metadata {
    name      = "${var.app_name}-config"
    namespace = local.namespace
    labels = merge(local.base_labels, {
      "app.kubernetes.io/component" = "runtime-config"
    })
  }

  data = local.config_data

  depends_on = [kubernetes_namespace_v1.this]
}

resource "kubernetes_service_account_v1" "api" {
  metadata {
    name      = "${var.app_name}-api"
    namespace = local.namespace
    labels    = local.api_selector_labels
  }

  automount_service_account_token = false

  depends_on = [kubernetes_namespace_v1.this]
}

resource "kubernetes_service_account_v1" "worker" {
  metadata {
    name      = "${var.app_name}-worker"
    namespace = local.namespace
    labels    = local.worker_selector_labels
  }

  automount_service_account_token = false

  depends_on = [kubernetes_namespace_v1.this]
}

resource "kubernetes_deployment_v1" "api" {
  metadata {
    name      = "${var.app_name}-api"
    namespace = local.namespace
    labels    = local.api_selector_labels
  }

  spec {
    replicas = var.api_hpa_enabled ? var.api_hpa_min_replicas : var.api_replicas

    selector {
      match_labels = local.api_selector_labels
    }

    template {
      metadata {
        labels = local.api_selector_labels
        annotations = {
          "checksum/config" = sha256(jsonencode(local.config_data))
        }
      }

      spec {
        service_account_name             = kubernetes_service_account_v1.api.metadata[0].name
        automount_service_account_token  = false
        termination_grace_period_seconds = 30

        dynamic "image_pull_secrets" {
          for_each = var.image_pull_secret_name == "" ? [] : [var.image_pull_secret_name]
          content {
            name = image_pull_secrets.value
          }
        }

        container {
          name              = "api"
          image             = var.image
          image_pull_policy = var.image_pull_policy
          command           = ["/app/gomposter-api"]

          port {
            name           = "http"
            container_port = var.api_port
          }

          env_from {
            config_map_ref {
              name = kubernetes_config_map_v1.runtime.metadata[0].name
            }
          }

          dynamic "env" {
            for_each = local.required_secret_keys
            iterator = secret_env
            content {
              name = secret_env.value
              value_from {
                secret_key_ref {
                  name = local.runtime_secret_name
                  key  = secret_env.value
                }
              }
            }
          }

          dynamic "env" {
            for_each = local.optional_secret_keys
            iterator = secret_env
            content {
              name = secret_env.value
              value_from {
                secret_key_ref {
                  name     = local.runtime_secret_name
                  key      = secret_env.value
                  optional = true
                }
              }
            }
          }

          readiness_probe {
            http_get {
              path = "/health"
              port = "http"
            }
            initial_delay_seconds = 5
            period_seconds        = 10
            timeout_seconds       = 2
            failure_threshold     = 3
          }

          liveness_probe {
            http_get {
              path = "/health"
              port = "http"
            }
            initial_delay_seconds = 20
            period_seconds        = 20
            timeout_seconds       = 2
            failure_threshold     = 3
          }

          resources {
            requests = var.api_resources.requests
            limits   = var.api_resources.limits
          }
        }
      }
    }
  }

  depends_on = [
    kubernetes_config_map_v1.runtime,
    kubernetes_secret_v1.runtime,
  ]
}

resource "kubernetes_service_v1" "api" {
  metadata {
    name      = "${var.app_name}-api"
    namespace = local.namespace
    labels    = local.api_selector_labels
  }

  spec {
    type = "ClusterIP"

    selector = local.api_selector_labels

    port {
      name        = "http"
      port        = var.service_port
      target_port = "http"
    }
  }

  depends_on = [kubernetes_namespace_v1.this]
}

resource "kubernetes_deployment_v1" "worker" {
  metadata {
    name      = "${var.app_name}-worker"
    namespace = local.namespace
    labels    = local.worker_selector_labels
  }

  spec {
    replicas = var.worker_replicas

    selector {
      match_labels = local.worker_selector_labels
    }

    template {
      metadata {
        labels = local.worker_selector_labels
        annotations = {
          "checksum/config" = sha256(jsonencode(local.config_data))
        }
      }

      spec {
        service_account_name             = kubernetes_service_account_v1.worker.metadata[0].name
        automount_service_account_token  = false
        termination_grace_period_seconds = 120

        dynamic "image_pull_secrets" {
          for_each = var.image_pull_secret_name == "" ? [] : [var.image_pull_secret_name]
          content {
            name = image_pull_secrets.value
          }
        }

        container {
          name              = "worker"
          image             = var.image
          image_pull_policy = var.image_pull_policy
          command           = ["/app/gomposter-worker"]

          env_from {
            config_map_ref {
              name = kubernetes_config_map_v1.runtime.metadata[0].name
            }
          }

          dynamic "env" {
            for_each = local.required_secret_keys
            iterator = secret_env
            content {
              name = secret_env.value
              value_from {
                secret_key_ref {
                  name = local.runtime_secret_name
                  key  = secret_env.value
                }
              }
            }
          }

          dynamic "env" {
            for_each = local.optional_secret_keys
            iterator = secret_env
            content {
              name = secret_env.value
              value_from {
                secret_key_ref {
                  name     = local.runtime_secret_name
                  key      = secret_env.value
                  optional = true
                }
              }
            }
          }

          resources {
            requests = var.worker_resources.requests
            limits   = var.worker_resources.limits
          }
        }
      }
    }
  }

  depends_on = [
    kubernetes_config_map_v1.runtime,
    kubernetes_secret_v1.runtime,
  ]
}

resource "kubernetes_horizontal_pod_autoscaler_v2" "api" {
  count = var.api_hpa_enabled ? 1 : 0

  metadata {
    name      = "${var.app_name}-api"
    namespace = local.namespace
    labels    = local.api_selector_labels
  }

  spec {
    min_replicas = var.api_hpa_min_replicas
    max_replicas = var.api_hpa_max_replicas

    scale_target_ref {
      api_version = "apps/v1"
      kind        = "Deployment"
      name        = kubernetes_deployment_v1.api.metadata[0].name
    }

    metric {
      type = "Resource"
      resource {
        name = "cpu"
        target {
          type                = "Utilization"
          average_utilization = var.api_hpa_cpu_average_utilization
        }
      }
    }
  }
}

resource "kubernetes_pod_disruption_budget_v1" "api" {
  metadata {
    name      = "${var.app_name}-api"
    namespace = local.namespace
    labels    = local.api_selector_labels
  }

  spec {
    min_available = var.api_pdb_min_available

    selector {
      match_labels = local.api_selector_labels
    }
  }
}

resource "kubernetes_pod_disruption_budget_v1" "worker" {
  metadata {
    name      = "${var.app_name}-worker"
    namespace = local.namespace
    labels    = local.worker_selector_labels
  }

  spec {
    min_available = var.worker_pdb_min_available

    selector {
      match_labels = local.worker_selector_labels
    }
  }
}

resource "kubernetes_ingress_v1" "api" {
  count = var.ingress_enabled ? 1 : 0

  metadata {
    name        = "${var.app_name}-api"
    namespace   = local.namespace
    labels      = local.api_selector_labels
    annotations = var.ingress_annotations
  }

  spec {
    ingress_class_name = var.ingress_class_name != "" ? var.ingress_class_name : null

    rule {
      host = var.ingress_host

      http {
        path {
          path      = "/"
          path_type = "Prefix"

          backend {
            service {
              name = kubernetes_service_v1.api.metadata[0].name
              port {
                number = var.service_port
              }
            }
          }
        }
      }
    }

    dynamic "tls" {
      for_each = var.ingress_tls_secret_name == "" ? [] : [var.ingress_tls_secret_name]
      content {
        hosts       = [var.ingress_host]
        secret_name = tls.value
      }
    }
  }
}
