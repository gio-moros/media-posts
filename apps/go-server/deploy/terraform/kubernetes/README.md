# Kubernetes Terraform Deployment

This module deploys the Go API and Temporal worker to an existing Kubernetes
cluster. It intentionally does not self-host Postgres, Redis, or Temporal:
use managed Postgres, managed Redis, and Temporal Cloud or an existing Temporal
cluster by default.

## Image

Build one image that contains both binaries:

```bash
docker build -t ghcr.io/your-org/postiz-go:latest /path/to/postiz-app/apps/go-server
docker push ghcr.io/your-org/postiz-go:latest
```

The API pod runs `/app/postiz-api`; the worker pod runs `/app/postiz-worker`.

## Runtime Secret

Recommended production path: create the secret outside Terraform so secret
values do not land in Terraform state.

```bash
kubectl create namespace postiz-go
kubectl -n postiz-go create secret generic postiz-go-runtime \
  --from-literal=DATABASE_URL='postgres://...' \
  --from-literal=REDIS_URL='redis://...' \
  --from-literal=JWT_SECRET='change-me'
```

Optional keys are read when present:

```text
AGENT_API_KEY
CHATBASE_TOKEN
AGENT_MEDIA_SSO_KEY
CLOUDFLARE_ACCOUNT_ID
CLOUDFLARE_ACCESS_KEY
CLOUDFLARE_SECRET_ACCESS_KEY
CLOUDFLARE_BUCKETNAME
GITHUB_CLIENT_SECRET
NEYNAR_SECRET_KEY
YOUTUBE_CLIENT_SECRET
POSTIZ_OAUTH_CLIENT_SECRET
STRIPE_SECRET_KEY
STRIPE_SIGNING_KEY
EMAIL_USER
EMAIL_PASS
RESEND_API_KEY
OPENAI_API_KEY
TELEGRAM_TOKEN
```

Set `cloudflare_bucket_url` in `terraform.tfvars` alongside those optional
secret keys to enable R2 multipart uploads.
Set `github_client_id`, `youtube_client_id`, or the `postiz_oauth_*` URL/client
settings when enabling the corresponding auth OAuth buttons. Set
`NEYNAR_SECRET_KEY` in the runtime secret when enabling Farcaster auth.
Set `STRIPE_SECRET_KEY` in the runtime secret and `stripe_publishable_key` in
`terraform.tfvars` when enabling live billing checkout and customer portal
sessions. Set `STRIPE_SIGNING_KEY` for webhook signature verification.
Set `email_provider`, `email_from_name`, and `email_from_address` when enabling
auth activation/password-reset and team invite email delivery. Use
`RESEND_API_KEY` for `email_provider = "resend"`, or `EMAIL_USER`/`EMAIL_PASS`
plus SMTP host settings for `email_provider = "nodemailer"`.
Set `OPENAI_API_KEY` in the runtime secret and `openai_image_model` in
`terraform.tfvars` when enabling live image generation.
Set `TELEGRAM_TOKEN` in the runtime secret when enabling live Telegram connect
update lookups. `telegram_api_base_url` and `moltbook_api_base_url` can be
overridden in `terraform.tfvars` for staging proxies or provider sandboxes.
Include the providers you want this Go worker to execute in `worker_task_queues`;
for example `["mock", "telegram", "moltbook"]` starts separate Temporal
activity workers for those provider queues.

For development only, set `create_runtime_secret = true` and pass the sensitive
values through environment variables such as `TF_VAR_database_url`. Terraform
state will contain those secret values.

## Apply

```bash
terraform init
terraform plan -var-file=terraform.tfvars
terraform apply -var-file=terraform.tfvars
```

Use `terraform.tfvars.example` as the starting point. The module creates a
namespace, ConfigMap, ServiceAccounts, API Deployment, worker Deployment,
ClusterIP Service, API HPA, PodDisruptionBudgets, and optional Ingress.

## Operational Notes

- API readiness uses `GET /health`, which fails when required runtime secrets
  are missing.
- `worker_task_queues` controls provider activity queues registered by
  `/app/postiz-worker`. Keep the default `["mock"]` for the local migrated
  provider path and add queue prefixes such as `x` or `linkedin` only as those
  provider adapters are ported.
- The worker has a 120 second termination grace period so Temporal activity
  shutdown can drain cleanly.
- API HPA is CPU-based by default. For heavier production use, add custom
  metrics for request rate and Temporal queue depth.
- Keep database, Redis, and Temporal endpoints private to the cluster network.
