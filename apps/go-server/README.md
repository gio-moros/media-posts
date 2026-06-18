# Gomposter Go Server Migration

This folder is the migration workspace for replacing the current NestJS backend
and Temporal orchestrator with Go while preserving the existing Gomposter frontend,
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
  Active feeds start/stop the Go Temporal autopost workflow, whose activity can
  create `AUTOPOST` draft posts from new RSS items, optionally rewrite copy via
  OpenAI chat completions, optionally attach generated media, and update
  `lastUrl`.
- `internal/billing`: authenticated billing compatibility routes for current
  subscription reads, checkout status, trial state, discount noops, local
  cancel acknowledgement, Stripe-backed checkout/portal session creation,
  proration invoice previews, super-admin charge listing with invoice PDFs,
  charge refunds, subscription cancellation, and Chatbase refund
  preview/refund cancellation when `STRIPE_SECRET_KEY` is configured.
- `internal/oauthapps`: developer OAuth app management backed by `"OAuthApp"`,
  including one-app-per-organization enforcement, encrypted client secrets,
  rotation, soft delete, authorization revocation on delete, public OAuth
  authorization-code issuance, and token exchange.
- `internal/integration`: provider catalogue, local mocked social connection,
  connected-channel listing, no-auth callback compatibility responses,
  extension-refresh token/integration validation, PostgreSQL-backed
  `"Integration"` upsert/list, and integration name/picture persistence.
- `internal/posts`: validation, schedule/create, calendar/list, detail
  retrieval, find-slot, and PostgreSQL-backed `"Post"` reads/writes for the
  mocked-provider flow.
- `internal/comments`: public post comment listing, authenticated post comment
  creation, and PostgreSQL-backed `"Comments"` reads/writes.
- `internal/copilot`: Copilot credit allowance compatibility, PostgreSQL-backed
  Mastra thread/message memory reads, local-safe empty fallbacks, and an
  OpenAI-backed CopilotKit runtime for chat/agent text responses when
  `OPENAI_API_KEY` is configured.
- `internal/publicagent`: API-key protected public agent ingestion with
  PostgreSQL-backed `"PopularPosts"` inserts and deterministic local agent
  state responses.
- `internal/enterprise`: Enterprise JWT-params route compatibility with safe
  invalid-token responses and explicit `501` for unported SaaS handoff/channel
  mutation flows.
- `internal/media`: media library listing, local multipart upload, Cloudflare
  R2 multipart create/sign/list/abort/complete flow, SSRF-guarded public URL
  ingestion, cloud/external media save, optional OpenAI-backed image generation
  with deterministic local fallback, metadata updates, soft delete, and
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
- `internal/teams`: organization team listing, invite-link generation,
  optional invite email delivery through Resend or SMTP, role guarded member
  removal, and PostgreSQL-backed `"UserOrganization"`/`"User"` access.
- `internal/thirdparty`: HeyGen/Reel.Farm catalogue metadata, saved
  organization integration list/add/delete backed by `"ThirdParty"`, provider
  API-key validation, HeyGen voices/avatars/video generation, Reel.Farm media
  listing/import normalization, and media-library import through the Go media
  service.
- `internal/users`: personal profile and email notification preference
  read/update routes, organization selector routes, API-key rotation, logout,
  and `"User"`/`"Media"`/`"Organization"` backed access.
- `internal/webhooks`: webhook list/create/update/delete, integration
  assignment joins, and test-send compatibility.
- `internal/worker`: Temporal workflow/activity registration plus the
  mocked-provider publish path that marks queued posts `PUBLISHED`, creates the
  success notification, creates refresh-needed/disabled-channel guard
  notifications, creates unsupported-provider publish-failure notifications,
  classifies provider publish failures into retry/reconnect/bad-body outcomes,
  retries refresh-token failures once after a registered provider token
  refresher persists new integration credentials,
  sends immediate info/failure emails through the configured Resend/SMTP
  provider using organization user preferences, queues successful publish
  notifications into the Go Temporal digest email workflow, starts/restarts the
  Go Temporal streak reminder workflow after successful publishes,
  dispatches matching webhooks best-effort, and schedules repeat child
  workflows for interval posts.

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
Gomposter routes are intentionally not wired. When DB-backed routes are enabled,
`cmd/api` also connects to Temporal and starts `postWorkflowV105`-compatible Go
workflows for scheduled posts. Configure `EMAIL_PROVIDER` plus sender settings
to enable auth activation/password-reset and team invite email delivery;
supported provider values are `resend` and `nodemailer`.

`cmd/worker` requires `DATABASE_URL` and Temporal connectivity. It registers
`PostWorkflow`, `AutoPostWorkflow`, `DigestEmailWorkflow`, `StreakWorkflow`,
and lookup/guard/autopost/digest/streak activities on the `main` task queue,
and it registers provider publish activities on the task queues listed in
`WORKER_TASK_QUEUES` (default: `mock`). Queue names follow the existing Gomposter
provider-prefix convention, so `linkedin-page` maps to the `linkedin` activity
queue. When `EMAIL_PROVIDER` and sender credentials are configured, publish
refresh-needed/disabled and provider bad-body failures also send worker emails
with the same TypeScript notification-service recipient rules: `info` to
organization users, and `fail` only to users who allow failure emails.
Successful publish notifications are signal-with-started into
`digest_email_workflow_{organizationId}` and batched for one hour before
sending one digest email per eligible recipient. Successful publish actions also
start `streak_{organizationId}` with terminate-existing semantics; the workflow
sets `"Organization"."streakSince"`, waits 22 hours, emails users who allow
streak reminders, waits two more hours, then clears the streak.

## Implemented Compatibility Surface

- Root/monitor: `GET /`, `GET /monitor/queue/{name}`, `GET /health`.
- Stripe webhooks: `POST /stripe` and `POST /stripe/` acknowledge irrelevant
  events; DB-backed mode handles subscription create/update/delete events by
  upserting/deleting subscriptions and applying downgrade side effects. When
  the subscription service is not wired, subscription mutation webhooks return
  `{ "ok": false }` without side effects. Stripe webhook signatures are verified
  when `STRIPE_SIGNING_KEY` is configured; live Stripe invoice/card retrieval
  remains an adapter gap.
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
  password-reset token handling. Provider OAuth link generation is implemented
  for GitHub, Google, generic OAuth, wallet challenge, and Farcaster-compatible
  empty links. Generic OAuth, GitHub, Google, Wallet, and Farcaster token exchange,
  existing-user login, and provider-user organization registration are
  implemented. Wallet challenges use the original `wallet:{publicKey}` short
  TTL key shape with Redis-backed storage when `REDIS_URL` is configured and an
  in-process fallback for local tests. Farcaster signer validation uses Neynar's
  signer status endpoint and requires `NEYNAR_SECRET_KEY` for live use.
  Activation, activation resend, and password-reset email delivery use the
  configured Resend or SMTP provider.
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
  `POST /autopost/send`. The worker rewrites RSS descriptions when
  `generateContent` is enabled and `OPENAI_API_KEY` is configured, and attaches
  generated media when `addPicture` is enabled.
- Billing compatibility: `GET /billing`, `GET /billing/check/{id}`,
  `GET /billing/check-discount`, `POST /billing/apply-discount`,
  `POST /billing/finish-trial`, `GET /billing/is-trial-finished`,
  `POST /billing/embedded`, `POST /billing/subscribe`, `GET /billing/portal`,
  `POST /billing/cancel`, `POST /billing/prorate`, `POST /billing/lifetime`,
  `GET /billing/charges`,
  `POST /billing/refund-charges`, `POST /billing/cancel-subscription`,
  `GET /billing/chatbase-refund/preview`, `POST /billing/chatbase-refund`,
  `POST /billing/add-subscription`. Checkout and portal routes return the
  existing explicit `501` JSON when `STRIPE_SECRET_KEY` is not configured; when
  configured, they create/reuse Stripe customers, products, prices, hosted
  checkout sessions, custom checkout client secrets, customer portal links, and
  proration invoice previews. Super-admin charge listing, charge refunds, and
  subscription cancellation use live Stripe when configured and keep
  deterministic local fallback bodies when not configured. Chatbase refund
  preview/refund endpoints use live Stripe to validate the latest
  subscription-backed charge, cap yearly refunds to one month, issue the
  partial refund, cancel Stripe subscriptions, and delete the local
  subscription row.
- Developer OAuth apps: `GET /user/oauth-app`, `POST /user/oauth-app`,
  `PUT /user/oauth-app`, `DELETE /user/oauth-app`,
  `POST /user/oauth-app/rotate-secret`.
- Public OAuth: `GET /oauth/authorize`, `POST /oauth/authorize`,
  `POST /oauth/token`.
- Copilot: `GET /copilot/credits`, `GET /copilot/list`,
  `GET /copilot/{thread}/list`. Thread and message reads use the existing
  `mastra_threads`/`mastra_messages` tables when the API is DB-backed and keep
  empty local fallbacks without a store. Runtime endpoints `POST /copilot/chat`
  and `POST /copilot/agent` accept the CopilotKit GraphQL runtime envelope,
  call OpenAI chat completions when `OPENAI_API_KEY` is configured, and persist
  generated user/assistant text memory back to the Mastra tables. Without a
  configured runtime key they return an explicit `501`.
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
  `PUT /integrations/{id}/customer-name`. Mock social auth URL generation
  returns a local frontend callback URL carrying signed org state; the no-auth
  mock callback consumes that state and creates/updates the mock channel. Public
  provider page connect resolves the `organization:{state}` Redis key when
  `REDIS_URL` is configured and reuses the same provider-page merge/update flow
  as authenticated page connect. Other unauthenticated callback paths validate
  basic request shape and return explicit adapter-gap responses until real
  provider adapters are ported. Extension refresh verifies the signed token, org-scoped
  integration, internal account id, and Chrome-extension provider eligibility
  before the remaining live cookie-auth adapter gap. Channel deletion
  soft-deletes the integration and scheduled post groups associated with it.
  Nickname/profile updates persist integration name/picture locally. Mention
  lookup returns cached `"Mentions"` rows; plug list/upsert/activation is backed
  by `"Plugs"`. Mock provider function calls validate integration/provider state
  before returning a Nest-compatible missing-function response. Live non-mock
  provider tools and OAuth URLs remain explicit adapter gaps.
- Posts: `GET /posts`, `GET /posts/list`, `GET /posts/group/{group}`,
  `GET /posts/group/{group}/debug-export`, `GET /posts/{id}`,
  `GET /posts/old`, `GET /posts/{id}/statistics`,
  `GET /posts/{id}/missing`, `GET /posts/find-slot`,
  `GET /posts/find-slot/{id}`, `GET /posts/tags`, `POST /posts/tags`,
  `PUT /posts/tags/{id}`, `DELETE /posts/tags/{id}`, `POST /posts/valid`,
  `POST /posts`, `POST /posts/generator/draft`, `POST /posts/generator`,
  `POST /posts/should-shortlink`, `POST /posts/separate-posts`,
  `PUT /posts/{id}/date`, `PUT /posts/{id}/release-id`,
  `POST /posts/{id}/comments`, `DELETE /posts/{group}`.
  `POST /posts/generator/draft` creates deterministic local draft posts from
  generated content groups; `POST /posts/generator` streams newline-delimited
  generator progress events plus deterministic local hook/content/date output.
- Public preview: `GET /public/posts/{id}`,
  `GET /public/posts/{id}/comments`.
- Public utility routes: `POST /public/t`, `POST /public/agent`,
  `POST /public/modify-subscription`, `GET /public/stream`. Tracking returns a
  stable `track` response and cookies locally; valid public agent calls insert
  deterministic `"PopularPosts"` rows when `AGENT_API_KEY` is configured;
  signed subscription modification disables excess channels and non-superadmin
  memberships in DB-backed mode and returns `{ "success": false }` when the
  subscription service is not wired; MP4 stream proxying validates public HTTPS
  URLs, revalidates redirects, and forwards upstream media headers.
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
  unported external/provider adapters return explicit `501` responses until
  those adapters are ported. Mock social auth URL generation returns a local
  frontend callback URL. Provider tool execution now performs the public
  integration/provider/tool contract checks and returns Nest-compatible `404`
  bodies for missing mock-provider tools.
- Provider utility adapters: `GET /integrations/telegram/updates` calls the
  live Telegram Bot API when `TELEGRAM_TOKEN` is configured, returning the
  Nest-compatible `chatId`/`lastChatId` connect payload. `POST
  /integrations/moltbook/register` and `GET /integrations/moltbook/status`
  call the live Moltbook API through the configured base URL while preserving
  the TypeScript controller's `{ "error": "..." }` and `{ "claimed": false }`
  fallback behavior. Authenticated `POST /integrations/provider/{id}/connect`
  now uses the same between-step page selection contract as Nest through
  injectable provider page fetchers and the Prisma-compatible page merge/update
  database mutation. The Go Temporal worker also includes live Telegram and
  Moltbook provider publishers: Telegram uses the configured bot token and
  channel chat ID, while Moltbook creates the root post and thread comments via
  the Moltbook API.
- Media: `GET /media`, `POST /media/upload-server`,
  `POST /media/upload-simple`, `POST /media/save-media`,
  `POST /media/information`, `DELETE /media/{id}`,
  `POST /media/create-multipart-upload`, `POST /media/prepare-upload-parts`,
  `POST /media/list-parts`, `POST /media/sign-part`,
  `POST /media/abort-multipart-upload`,
  `POST /media/complete-multipart-upload`,
  `GET /media/video-options`, `GET /media/generate-video/{type}/allowed`,
  `POST /media/generate-image`, `POST /media/generate-image-with-prompt`,
  `POST /media/generate-video`, `POST /media/video/function`. The
  generated-image routes use OpenAI image generation when `OPENAI_API_KEY` is
  configured and otherwise return a deterministic local PNG data URL or saved
  media row so local/frontend flows work without a live image model.
- Notifications: `GET /notifications`, `GET /notifications/list`.
- Sets: `GET /sets`, `POST /sets`, `PUT /sets`, `DELETE /sets/{id}`.
- Settings: `GET /settings/shortlink`, `POST /settings/shortlink`.
- Signatures: `GET /signatures`, `GET /signatures/default`,
  `POST /signatures`, `PUT /signatures/{id}`, `DELETE /signatures/{id}`.
- Subscriptions: `GET /user/subscription`,
  `GET /user/subscription/tiers`.
- Team settings: `GET /settings/team`, `POST /settings/team`,
  `DELETE /settings/team/{id}`. Invite links are signed with the same one-hour
  JWT payload shape as Nest; when `sendEmail` is true and an email provider is
  configured, the invite email is delivered through Resend or SMTP.
- Third-party integrations: `GET /third-party/list`, `GET /third-party`,
  `POST /third-party/{identifier}`, `DELETE /third-party/{id}`,
  `POST /third-party/{id}/submit`,
  `POST /third-party/function/{id}/{functionName}`,
  `POST /third-party/{id}/import`. HeyGen and Reel.Farm calls use decrypted
  saved API keys and import returned media through the configured media service.
- Webhooks: `GET /webhooks`, `POST /webhooks`, `PUT /webhooks`,
  `DELETE /webhooks/{id}`, `POST /webhooks/send`.

The covered local E2E path is: resolve user context, connect a mocked provider,
list channels, find a slot, validate a post, create a queued post, start the
Temporal post workflow, publish through the mocked provider activity, mark the
post `PUBLISHED`, create the same in-app success notification used by the
TypeScript workflow, dispatch matching webhooks best-effort, list it back
through the minified calendar/list contracts, and load the editor detail shape
by post ID/group. The cross-package Temporal
test for this lives in `internal/e2e`; the HTTP mocked-provider flow in
`internal/httpserver` covers tag CRUD, connect, create, list, reschedule,
media upload, R2 multipart upload completion, image-bearing post payloads,
generated image data URL/saved-image fallback coverage,
old-post selector, detail, public preview, super-admin debug export,
notification count/list read marker,
user profile/email notification preferences, organization selection,
API-key rotation, admin errors/platforms/stats, billing
read/check/trial/prorate/charges compatibility, autopost
create/list/RSS-preview/active/delete and RSS-to-draft workflow activity with generated copy/media attachment,
integration settings/time/enable/disable, customer assignment, approved OAuth
app list/revoke, developer OAuth app create/read/update/rotate/delete, public
OAuth authorize/token exchange, subscription read/tiers, set CRUD, shortlink
preference read/update, signature CRUD/default lookup, team list/invite/delete,
third-party provider list/add/list-media/import/delete, analytics fallback
routes, public API-key `v1` is-connected/find-slot/upload/integration/group/post
list/social-auth URL/integration-settings metadata/integration-trigger contract/notification pagination coverage,
Copilot credits/list/message fallback, OpenAI runtime route, and Mastra-memory
route coverage,
Stripe ignored-event webhook acknowledgement, Enterprise invalid-token safety response,
no-auth mock social callback and extension-refresh invalid-token/non-extension coverage,
public tracking/agent route coverage,
user tracking/SSO fallback/join-org coverage, integration plug/social adapter
coverage, mock provider function-missing contract coverage,
generated draft creation, post streaming generator local fallback coverage,
announcement CRUD, webhook CRUD/test-send, public/auth comments, and delete
through the calendar/preview routes.
Both run with `go test ./...`.

## Remaining Migration Gaps

The Go worker now covers the local mocked-provider post path, but it is not yet
feature-equivalent with the TypeScript orchestrator. Remaining work includes
the remaining real social provider publish/comment adapters, live provider token refresh adapters,
real social provider analytics adapters, media conversion,
non-mock public API social auth/tool/status adapters,
non-mock no-auth social callback flows backed by Redis/provider
OAuth/page-fetching and live Chrome-extension cookie auth/token refresh,
full Mastra agent tool execution parity beyond text chat completions, live post
generator AI research/image generation/agent graph execution, live provider
page fetchers, Enterprise SaaS
handoff/channel mutation
internals, additional live Stripe API lookups, and any
remaining provider-specific route behavior. Do not add a custom polling
scheduler as a shortcut; Temporal remains the durable workflow runtime for this
migration.
