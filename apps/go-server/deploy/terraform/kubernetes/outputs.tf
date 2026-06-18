output "namespace" {
  description = "Namespace containing the Gomposter Go deployment."
  value       = local.namespace
}

output "api_deployment_name" {
  description = "API Deployment name."
  value       = kubernetes_deployment_v1.api.metadata[0].name
}

output "worker_deployment_name" {
  description = "Worker Deployment name."
  value       = kubernetes_deployment_v1.worker.metadata[0].name
}

output "api_service_name" {
  description = "API Service name."
  value       = kubernetes_service_v1.api.metadata[0].name
}

output "runtime_secret_name" {
  description = "Runtime Secret referenced by API and worker pods."
  value       = local.runtime_secret_name
}

output "api_ingress_name" {
  description = "API Ingress name when ingress_enabled is true."
  value       = var.ingress_enabled ? kubernetes_ingress_v1.api[0].metadata[0].name : null
}
