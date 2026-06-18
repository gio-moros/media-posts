DO $$
BEGIN
  ALTER TYPE "Role" ADD VALUE IF NOT EXISTS 'COMPLIANCE';
EXCEPTION
  WHEN undefined_object THEN
    NULL;
END $$;

CREATE TABLE IF NOT EXISTS "PostReview" (
  id TEXT PRIMARY KEY,
  "organizationId" TEXT NOT NULL,
  "submitterUserId" TEXT NULL,
  status TEXT NOT NULL DEFAULT 'PENDING',
  "requestedPublishDate" TIMESTAMPTZ NOT NULL,
  snapshot TEXT NOT NULL,
  "policySnapshot" TEXT NULL,
  "decisionReason" TEXT NULL,
  "decidedByUserId" TEXT NULL,
  "decidedAt" TIMESTAMPTZ NULL,
  "createdAt" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  "updatedAt" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  "deletedAt" TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS "PostReview_organizationId_idx" ON "PostReview" ("organizationId");
CREATE INDEX IF NOT EXISTS "PostReview_submitterUserId_idx" ON "PostReview" ("submitterUserId");
CREATE INDEX IF NOT EXISTS "PostReview_status_idx" ON "PostReview" (status);
CREATE INDEX IF NOT EXISTS "PostReview_requestedPublishDate_idx" ON "PostReview" ("requestedPublishDate");
CREATE INDEX IF NOT EXISTS "PostReview_createdAt_idx" ON "PostReview" ("createdAt");
CREATE INDEX IF NOT EXISTS "PostReview_deletedAt_idx" ON "PostReview" ("deletedAt");

CREATE TABLE IF NOT EXISTS "PostReviewPost" (
  id TEXT PRIMARY KEY,
  "reviewId" TEXT NOT NULL,
  "postId" TEXT NOT NULL,
  "integrationId" TEXT NULL,
  "integrationName" TEXT NULL,
  "providerIdentifier" TEXT NOT NULL,
  "group" TEXT NULL,
  content TEXT NULL,
  "createdAt" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT "PostReviewPost_reviewId_postId_key" UNIQUE ("reviewId", "postId")
);

CREATE INDEX IF NOT EXISTS "PostReviewPost_reviewId_idx" ON "PostReviewPost" ("reviewId");
CREATE INDEX IF NOT EXISTS "PostReviewPost_postId_idx" ON "PostReviewPost" ("postId");
CREATE INDEX IF NOT EXISTS "PostReviewPost_integrationId_idx" ON "PostReviewPost" ("integrationId");
CREATE INDEX IF NOT EXISTS "PostReviewPost_providerIdentifier_idx" ON "PostReviewPost" ("providerIdentifier");
CREATE INDEX IF NOT EXISTS "PostReviewPost_group_idx" ON "PostReviewPost" ("group");

CREATE TABLE IF NOT EXISTS "PostReviewEvent" (
  id TEXT PRIMARY KEY,
  "reviewId" TEXT NOT NULL,
  "organizationId" TEXT NOT NULL,
  "actorUserId" TEXT NULL,
  type TEXT NOT NULL,
  payload TEXT NULL,
  "createdAt" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS "PostReviewEvent_reviewId_idx" ON "PostReviewEvent" ("reviewId");
CREATE INDEX IF NOT EXISTS "PostReviewEvent_organizationId_idx" ON "PostReviewEvent" ("organizationId");
CREATE INDEX IF NOT EXISTS "PostReviewEvent_actorUserId_idx" ON "PostReviewEvent" ("actorUserId");
CREATE INDEX IF NOT EXISTS "PostReviewEvent_type_idx" ON "PostReviewEvent" (type);
CREATE INDEX IF NOT EXISTS "PostReviewEvent_createdAt_idx" ON "PostReviewEvent" ("createdAt");

CREATE TABLE IF NOT EXISTS "PostReviewEmail" (
  id TEXT PRIMARY KEY,
  "reviewId" TEXT NOT NULL,
  "organizationId" TEXT NOT NULL,
  "recipientUserId" TEXT NULL,
  "recipientEmail" TEXT NOT NULL,
  subject TEXT NOT NULL,
  html TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'QUEUED',
  attempts INTEGER NOT NULL DEFAULT 0,
  error TEXT NULL,
  "sentAt" TIMESTAMPTZ NULL,
  "createdAt" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  "updatedAt" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS "PostReviewEmail_reviewId_idx" ON "PostReviewEmail" ("reviewId");
CREATE INDEX IF NOT EXISTS "PostReviewEmail_organizationId_idx" ON "PostReviewEmail" ("organizationId");
CREATE INDEX IF NOT EXISTS "PostReviewEmail_recipientUserId_idx" ON "PostReviewEmail" ("recipientUserId");
CREATE INDEX IF NOT EXISTS "PostReviewEmail_recipientEmail_idx" ON "PostReviewEmail" ("recipientEmail");
CREATE INDEX IF NOT EXISTS "PostReviewEmail_status_idx" ON "PostReviewEmail" (status);
CREATE INDEX IF NOT EXISTS "PostReviewEmail_createdAt_idx" ON "PostReviewEmail" ("createdAt");
