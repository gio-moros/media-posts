# Postiz Go Server Migration

This folder is the migration workspace for replacing the current NestJS backend
and Temporal orchestrator with Go while preserving the existing Postiz frontend,
database, Docker, auth, upload, and REST contracts.

## Scope

- `cmd/api`: Go API process that will replace `apps/backend`.
- `cmd/worker`: Go worker process that will replace `apps/orchestrator`.
- `internal/config`: shared environment loading and validation.
- `internal/httpserver`: API HTTP server bootstrap and compatibility endpoints.
- `internal/account`: local auth, JWT/cookie compatibility, public API-key /
  OAuth-token org context, and PostgreSQL-backed user/org access.
- `internal/admin`: super-admin error listing/platform filters and aggregate
  stats backed by `"Errors"`, `"Post"`, and `"Integration"`.
- `internal/analytics`: org-scoped analytics route contracts for integration
  and post analytics with provider-adapter fallback responses.
- `internal/announcements`: authenticated announcement banner list plus
  super-admin create/delete backed by `"Announcement"`.
- `internal/approvedapps`: approved OAuth app listing/revocation backed by
  `"OAuthAuthorization"`, `"OAuthApp"`, and app pictures.
- `internal/autopost`: organization-scoped RSS autopost list/create/update,
  active toggling, soft delete, and RSS feed preview backed by `"AutoPost"`.
  Workflow start/stop hooks are isolated for later Temporal wiring.
- `internal/billing`: authenticated billing compatibility routes for current
  subscription reads, checkout status, trial state, discount noops, prorate
  display, local cancel acknowledgement, and super-admin refund/charge
  placeholders; live Stripe checkout/portal/session creation is explicitly not
  implemented yet.
- `internal/oauthapps`: developer OAuth app management backed by `"OAuthApp"`,
  including one-app-per-organization enforcement, encrypted client secrets,
  rotation, soft delete, authorization revocation on delete, public OAuth
  authorization-code issuance, and token exchange.
- `internal/integration`: provider catalogue, local mocked social connection,
  connected-channel listing, no-auth callback compatibility responses,
  PostgreSQL-backed `"Integration"` upsert/list, and integration name/picture
  persistence.
- `internal/posts`: validation, schedule/create, calendar/list, detail
  retrieval, find-slot, and PostgreSQL-backed `"Post"` reads/writes for the
  mocked-provider flow.
- `internal/comments`: public post comment listing, authenticated post comment
  creation, and PostgreSQL-backed `"Comments"` reads/writes.
- `internal/copilot`: Copilot credit allowance compatibility and local-safe
  empty thread/message fallbacks; live OpenAI/Mastra runtime execution is
  explicitly not implemented yet.
- `internal/enterprise`: Enterprise JWT-params route compatibility with safe
  invalid-token responses and explicit `501` for unported SaaS handoff/channel
  mutation flows.
- `internal/media`: media library listing, local multipart upload, Cloudflare
  R2 multipart create/sign/list/abort/complete flow, SSRF-guarded public URL
  ingestion, cloud/external media save, metadata updates, soft delete, and
  PostgreSQL-backed `"Media"` reads/writes.
- `internal/notifications`: unread notification count, latest authenticated
  notification list/read marker, public API paginated organization
  notifications, and PostgreSQL-backed `"Notifications"`/`"User"` access.
- `internal/sets`: organization-scoped content set list/create/update/delete
  and PostgreSQL-backed `"Sets"` reads/writes.
- `internal/settings`: organization shortlink preference read/update and
  PostgreSQL-backed `"Organization"` access.
- `internal/signatures`: organization-scoped signature CRUD, default signature
  lookup, and PostgreSQL-backed `"Signatures"` reads/writes.
- `internal/subscriptions`: admin-gated current subscription read backed by
  `"Subscription"`, signed public subscription downgrade side effects, and
  deterministic Stripe-compatible package tiers.
- `internal/stripehook`: unauthenticated Stripe webhook route compatibility
  with safe acknowledgement for irrelevant events plus DB-backed subscription
  create/update/delete side effects when the subscription store is wired.
- `internal/teams`: organization team listing, invite-link generation, role
  guarded member removal, and PostgreSQL-backed `"UserOrganization"`/`"User"`
  access.
- `internal/thirdparty`: HeyGen/Reel.Farm catalogue metadata, saved
  organization integration list/add/delete backed by `"ThirdParty"`, and
  local-safe provider function/import/submit compatibility responses.
- `internal/users`: personal profile and email notification preference
  read/update routes, organization selector routes, API-key rotation, logout,
  and `"User"`/`"Media"`/`"Organization"` backed access.
- `internal/webhooks`: webhook list/create/update/delete, integration
  assignment joins, and test-send compatibility.
- `internal/worker`: Temporal workflow/activity registration plus the
  mocked-provider publish path that marks queued posts `PUBLISHED`.

## Compatibility Rules

- Keep current REST paths and JSON shapes stable for the Next.js frontend.
- Keep PostgreSQL as the source of truth and preserve the existing Prisma schema.
- Keep Redis as cache, rate-limit, and short-lived state only.
- Keep Temporal as the durable workflow runtime.
- Do not add Kafka, Redpanda, or MSK unless a later migration phase introduces a
  real cross-service event-streaming requirement.

## Local Commands

```bash
go test ./...
go run ./cmd/api
go run ./cmd/worker
```

`cmd/api` requires `DATABASE_URL` and `JWT_SECRET` to enable the database-backed
routes. Without those it still serves health/root endpoints, but authenticated
Postiz routes are intentionally not wired. When DB-backed routes are enabled,
`cmd/api` also connects to Temporal and starts `postWorkflowV105`-compatible Go
workflows for scheduled posts.

`cmd/worker` requires `DATABASE_URL` and Temporal connectivity. It registers
`PostWorkflow` on the `main` task queue and runs provider-specific publish
activities on the provider task queue passed by the API workflow starter.

## Implemented Compatibility Surface

- Root/monitor: `GET /`, `GET /monitor/queue/{name}`, `GET /health`.
- Stripe webhooks: `POST /stripe` and `POST /stripe/` acknowledge irrelevant
  events; DB-backed mode handles subscription create/update/delete events by
  upserting/deleting subscriptions and applying downgrade side effects. Raw
  Stripe signature verification and live Stripe invoice/card retrieval remain
  adapter gaps.
- Enterprise: `POST /enterprise/create-user`, `POST /enterprise/url`,
  `POST /enterprise/delete-channel`. Invalid signed params return the same safe
  false-style bodies as Nest; valid handoff/channel mutation flows return `501`
  until the provider/organization mutation layer is ported.
- Auth: `GET /auth/can-register`, `POST /auth/login`,
  `POST /auth/register`, `POST /auth/forgot`,
  `POST /auth/forgot-return`, `GET /auth/oauth-mobile-callback`,
  `GET /auth/oauth/{provider}`, `POST /auth/activate`,
  `POST /auth/resend-activation`, `POST /auth/oauth/{provider}/exists`.
  Local auth is functional, including signed activation-code login and signed
  password-reset token handling; activation/password email delivery and provider
  OAuth routes return safe fallback bodies or explicit `501` adapter gaps until
  those adapters are ported.
- Admin: `GET /admin/errors`, `GET /admin/errors/platforms`,
  `GET /admin/stats`.
- Analytics: `GET /analytics/{integration}`,
  `GET /analytics/post/{postId}`.
- Announcements: `GET /announcements`, `POST /announcements`,
  `DELETE /announcements/{id}`.
- Approved apps: `GET /user/approved-apps`,
  `DELETE /user/approved-apps/{id}`.
- Autopost: `GET /autopost`, `POST /autopost`, `PUT /autopost/{id}`,
  `DELETE /autopost/{id}`, `POST /autopost/{id}/active`,
  `POST /autopost/send`.
- Billing compatibility: `GET /billing`, `GET /billing/check/{id}`,
  `GET /billing/check-discount`, `POST /billing/apply-discount`,
  `POST /billing/finish-trial`, `GET /billing/is-trial-finished`,
  `POST /billing/cancel`, `POST /billing/prorate`,
  `POST /billing/lifetime`, `GET /billing/charges`,
  `POST /billing/refund-charges`, `POST /billing/cancel-subscription`,
  `GET /billing/chatbase-refund/preview`, `POST /billing/chatbase-refund`,
  `POST /billing/add-subscription`. Live Stripe checkout routes
  `POST /billing/embedded`, `POST /billing/subscribe`, and
  `GET /billing/portal` return `501` until the Stripe integration is ported.
- Developer OAuth apps: `GET /user/oauth-app`, `POST /user/oauth-app`,
  `PUT /user/oauth-app`, `DELETE /user/oauth-app`,
  `POST /user/oauth-app/rotate-secret`.
- Public OAuth: `GET /oauth/authorize`, `POST /oauth/authorize`,
  `POST /oauth/token`.
- Copilot: `GET /copilot/credits`, `GET /copilot/list`,
  `GET /copilot/{thread}/list`. Runtime endpoints `POST /copilot/chat` and
  `POST /copilot/agent` return `501` until the OpenAI/Mastra runtime adapter is
  ported.
- Current user: `GET /user/self`, `GET /user/chatbase-token`,
  `GET /user/agent-media-sso`, `GET /user/impersonate`,
  `POST /user/impersonate`, `GET /user/personal`, `POST /user/personal`,
  `GET /user/email-notifications`, `POST /user/email-notifications`,
  `GET /user/organizations`, `POST /user/join-org`,
  `POST /user/change-org`, `POST /user/api-key/rotate`,
  `POST /user/logout`, `POST /user/t`. SSO token routes are functional when
  their secrets are configured; super-admin impersonation search matches
  `"UserOrganization"` memberships by organization id, user id, name, or email.
  Valid invite joins create `"UserOrganization"` memberships while invalid, expired,
  reused, or plan-blocked invites return `{ "id": null }`.
- Integrations: `GET /integrations`, `GET /integrations/list`,
  `GET /integrations/customers`, `POST /integrations/provider/{id}/connect`,
  `GET /integrations/{identifier}/internal-plugs`,
  `GET /integrations/social/{integration}`,
  `POST /integrations/social-connect/mock`,
  `POST /integrations/public/provider/{id}/connect`,
  `POST /integrations/extension-refresh`, `POST /integrations/{id}/settings`,
  `POST /integrations/{id}/nickname`, `GET /integrations/{id}`,
  `POST /integrations/{id}/time`, `POST /integrations/mentions`,
  `POST /integrations/function`, `POST /integrations/disable`,
  `POST /integrations/enable`, `DELETE /integrations`,
  `GET /integrations/plug/list`, `GET /integrations/{id}/plugs`,
  `POST /integrations/{id}/plugs`, `PUT /integrations/plugs/{id}/activate`,
  `GET /integrations/telegram/updates`,
  `POST /integrations/moltbook/register`,
  `GET /integrations/moltbook/status`, `PUT /integrations/{id}/group`,
  `PUT /integrations/{id}/customer-name`. Unauthenticated callback/provider
  connect/extension refresh paths validate basic request shape and return
  explicit adapter-gap responses until Redis state and real provider adapters
  are ported. Channel deletion soft-deletes the integration and scheduled post
  groups associated with it. Nickname/profile updates persist integration
  name/picture locally. Mention lookup returns cached `"Mentions"` rows; plug
  list/upsert/activation is backed by `"Plugs"`. Live provider tools remain
  explicit adapter gaps.
- Posts: `GET /posts`, `GET /posts/list`, `GET /posts/group/{group}`,
  `GET /posts/group/{group}/debug-export`, `GET /posts/{id}`,
  `GET /posts/old`, `GET /posts/{id}/statistics`,
  `GET /posts/{id}/missing`, `GET /posts/find-slot`,
  `GET /posts/find-slot/{id}`, `GET /posts/tags`, `POST /posts/tags`,
  `PUT /posts/tags/{id}`, `DELETE /posts/tags/{id}`, `POST /posts/valid`,
  `POST /posts`, `POST /posts/generator/draft`, `POST /posts/generator`,
  `POST /posts/should-shortlink`, `POST /posts/separate-posts`,
  `PUT /posts/{id}/date`, `PUT /posts/{id}/release-id`,
  `POST /posts/{id}/comments`, `DELETE /posts/{group}`. Generator routes
  return `501` until the agent graph runtime is ported.
- Public preview: `GET /public/posts/{id}`,
  `GET /public/posts/{id}/comments`.
- Public utility routes: `POST /public/t`, `POST /public/agent`,
  `POST /public/modify-subscription`, `GET /public/stream`. Tracking returns a
  stable `track` response and cookies locally; signed subscription modification
  disables excess channels and non-superadmin memberships in DB-backed mode; MP4
  stream proxying validates public HTTPS URLs, revalidates redirects, and
  forwards upstream media headers. Valid agent handoff returns `501` until its
  backing service is ported.
- Public API v1: API-key/OAuth-token authenticated compatibility for
  `POST /public/v1/upload`, `POST /public/v1/upload-from-url`,
  `GET /public/v1/find-slot/{id}`, `GET /public/v1/posts`,
  `POST /public/v1/posts`,
  `DELETE /public/v1/posts/{id}`, `DELETE /public/v1/posts/group/{group}`,
  `GET /public/v1/is-connected`, `GET /public/v1/groups`,
  `GET /public/v1/integrations`, `GET /public/v1/social/{integration}`,
  `GET /public/v1/notifications`,
  `POST /public/v1/generate-video`, `POST /public/v1/video/function`,
  `DELETE /public/v1/integrations/{id}`,
  `GET /public/v1/integration-settings/{id}`,
  `GET /public/v1/posts/{id}/missing`,
  `PUT /public/v1/posts/{id}/status`,
  `PUT /public/v1/posts/{id}/release-id`,
  `GET /public/v1/analytics/{integration}`,
  `GET /public/v1/analytics/post/{postId}`,
  `POST /public/v1/integration-trigger/{id}`. Public API routes that require
  unported external/provider adapters, including social auth URL generation and
  provider tool execution, return
  explicit `501` responses until those adapters are ported.
- Media: `GET /media`, `POST /media/upload-server`,
  `POST /media/upload-simple`, `POST /media/save-media`,
  `POST /media/information`, `DELETE /media/{id}`,
  `POST /media/create-multipart-upload`, `POST /media/prepare-upload-parts`,
  `POST /media/list-parts`, `POST /media/sign-part`,
  `POST /media/abort-multipart-upload`,
  `POST /media/complete-multipart-upload`,
  `GET /media/video-options`, `GET /media/generate-video/{type}/allowed`,
  `POST /media/generate-image`, `POST /media/generate-image-with-prompt`,
  `POST /media/generate-video`, `POST /media/video/function`.
- Notifications: `GET /notifications`, `GET /notifications/list`.
- Sets: `GET /sets`, `POST /sets`, `PUT /sets`, `DELETE /sets/{id}`.
- Settings: `GET /settings/shortlink`, `POST /settings/shortlink`.
- Signatures: `GET /signatures`, `GET /signatures/default`,
  `POST /signatures`, `PUT /signatures/{id}`, `DELETE /signatures/{id}`.
- Subscriptions: `GET /user/subscription`,
  `GET /user/subscription/tiers`.
- Team settings: `GET /settings/team`, `POST /settings/team`,
  `DELETE /settings/team/{id}`.
- Third-party integrations: `GET /third-party/list`, `GET /third-party`,
  `POST /third-party/{identifier}`, `DELETE /third-party/{id}`,
  `POST /third-party/{id}/submit`,
  `POST /third-party/function/{id}/{functionName}`,
  `POST /third-party/{id}/import`.
- Webhooks: `GET /webhooks`, `POST /webhooks`, `PUT /webhooks`,
  `DELETE /webhooks/{id}`, `POST /webhooks/send`.

The covered local E2E path is: resolve user context, connect a mocked provider,
list channels, find a slot, validate a post, create a queued post, start the
Temporal post workflow, publish through the mocked provider activity, mark the
post `PUBLISHED`, list it back through the minified calendar/list contracts,
and load the editor detail shape by post ID/group. The cross-package Temporal
test for this lives in `internal/e2e`; the HTTP mocked-provider flow in
`internal/httpserver` covers tag CRUD, connect, create, list, reschedule,
media upload, R2 multipart upload completion, image-bearing post payloads,
old-post selector, detail, public preview, super-admin debug export,
notification count/list read marker,
user profile/email notification preferences, organization selection,
API-key rotation, admin errors/platforms/stats, billing
read/check/trial/prorate/charges compatibility, autopost
create/list/RSS-preview/active/delete,
integration settings/time/enable/disable, customer assignment, approved OAuth
app list/revoke, developer OAuth app create/read/update/rotate/delete, public
OAuth authorize/token exchange, subscription read/tiers, set CRUD, shortlink
preference read/update, signature CRUD/default lookup, team list/invite/delete,
third-party provider list/add/list-media/import/delete, analytics fallback
routes, public API-key `v1` is-connected/find-slot/upload/integration/group/post
list/notification pagination coverage, Copilot credits/list fallback coverage,
Stripe ignored-event webhook acknowledgement, Enterprise invalid-token safety response,
no-auth integration extension-refresh invalid-token coverage,
public tracking route coverage,
user tracking/SSO fallback/join-org coverage, integration plug/social adapter
coverage, post generator adapter-gap coverage,
announcement CRUD, webhook CRUD/test-send, public/auth comments, and delete
through the calendar/preview routes.
Both run with `go test ./...`.

## Remaining Migration Gaps

The Go worker now covers the local mocked-provider post path, but it is not yet
feature-equivalent with the TypeScript orchestrator. Remaining work includes
real social provider publish/comment adapters, token refresh workflows,
real social provider analytics adapters,
notifications/webhooks, repeat posts, media conversion, live Stripe
checkout/portal/session creation,
Autopost Temporal workflow execution, real HeyGen/Reel.Farm provider API
execution and media import, public API social auth/tool/status adapters,
invite email delivery, email/streak workflows, no-auth social callback
flows backed by Redis/provider OAuth/page-fetching/chrome-extension refresh,
live Copilot/Mastra/OpenAI runtime execution, post generator/agent graph
execution, public agent insertion, provider page connect,
Telegram/Moltbook live provider calls, Enterprise SaaS handoff/channel mutation
internals, Stripe webhook signature validation/live Stripe API lookups, and any
remaining provider-specific route behavior. Do not add a custom polling
scheduler as a shortcut; Temporal remains the durable workflow runtime for this
migration.
