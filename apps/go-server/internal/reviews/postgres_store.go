package reviews

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) CreateReview(ctx context.Context, req CreateReviewRequest) (Review, error) {
	if len(req.Posts) == 0 {
		return Review{}, ErrInvalidReview
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = StatusPending
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Review{}, err
	}
	defer rollback(tx)

	reviewID := newID()
	const reviewQuery = `INSERT INTO "PostReview" (id, "organizationId", "submitterUserId", status, "requestedPublishDate", snapshot, "policySnapshot", "createdAt", "updatedAt") VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, NULLIF($7, ''), NOW(), NOW()) RETURNING id, "organizationId", COALESCE("submitterUserId", ''), status, "requestedPublishDate", COALESCE(snapshot, ''), COALESCE("policySnapshot", ''), "createdAt", "updatedAt"`
	review, err := scanReview(tx.QueryRowContext(ctx, reviewQuery, reviewID, req.OrganizationID, req.SubmitterUserID, status, req.RequestedPublishDate, req.Snapshot, req.PolicySnapshot))
	if err != nil {
		return Review{}, err
	}

	for _, post := range req.Posts {
		_, err := tx.ExecContext(
			ctx,
			`INSERT INTO "PostReviewPost" (id, "reviewId", "postId", "integrationId", "integrationName", "providerIdentifier", "group", content, "createdAt") VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6, NULLIF($7, ''), NULLIF($8, ''), NOW())`,
			newID(),
			review.ID,
			post.PostID,
			post.IntegrationID,
			post.IntegrationName,
			post.ProviderIdentifier,
			post.Group,
			post.Content,
		)
		if err != nil {
			return Review{}, err
		}
	}
	review.Posts = append([]ReviewPost(nil), req.Posts...)

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO "PostReviewEvent" (id, "reviewId", "organizationId", "actorUserId", type, payload, "createdAt") VALUES ($1, $2, $3, NULLIF($4, ''), 'SUBMITTED', $5, NOW())`,
		newID(),
		review.ID,
		req.OrganizationID,
		req.SubmitterUserID,
		req.Snapshot,
	)
	if err != nil {
		return Review{}, err
	}

	if len(req.Recipients) == 0 {
		_, err = tx.ExecContext(
			ctx,
			`INSERT INTO "PostReviewEvent" (id, "reviewId", "organizationId", type, payload, "createdAt") VALUES ($1, $2, $3, 'EMAIL_SKIPPED', $4, NOW())`,
			newID(),
			review.ID,
			req.OrganizationID,
			`{"reason":"no_recipients"}`,
		)
		if err != nil {
			return Review{}, err
		}
	} else {
		emailHTML := strings.ReplaceAll(req.EmailHTML, reviewIDPlaceholder, review.ID)
		for _, recipient := range req.Recipients {
			address := strings.TrimSpace(recipient.Email)
			if address == "" {
				continue
			}
			_, err = tx.ExecContext(
				ctx,
				`INSERT INTO "PostReviewEmail" (id, "reviewId", "organizationId", "recipientUserId", "recipientEmail", subject, html, status, attempts, "createdAt", "updatedAt") VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, 'QUEUED', 0, NOW(), NOW())`,
				newID(),
				review.ID,
				req.OrganizationID,
				recipient.UserID,
				address,
				req.EmailSubject,
				emailHTML,
			)
			if err != nil {
				return Review{}, err
			}
		}
		_, err = tx.ExecContext(
			ctx,
			`INSERT INTO "PostReviewEvent" (id, "reviewId", "organizationId", type, payload, "createdAt") VALUES ($1, $2, $3, 'EMAIL_QUEUED', $4, NOW())`,
			newID(),
			review.ID,
			req.OrganizationID,
			fmt.Sprintf(`{"recipients":%d}`, len(req.Recipients)),
		)
		if err != nil {
			return Review{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return Review{}, err
	}
	return review, nil
}

func (s *PostgresStore) ReviewerRecipients(ctx context.Context, orgID string) ([]EmailRecipient, error) {
	recipients, err := s.reviewerRecipientsByRoles(ctx, orgID, []string{RoleCompliance})
	if err != nil || len(recipients) > 0 {
		return recipients, err
	}
	return s.reviewerRecipientsByRoles(ctx, orgID, []string{RoleAdmin, RoleSuperAdmin})
}

func (s *PostgresStore) reviewerRecipientsByRoles(ctx context.Context, orgID string, roles []string) ([]EmailRecipient, error) {
	if len(roles) == 0 {
		return nil, nil
	}
	placeholders := make([]string, 0, len(roles))
	args := []any{orgID}
	for _, role := range roles {
		args = append(args, role)
		placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)))
	}
	query := `SELECT u.id, u.email, uo.role FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = $1 AND uo.disabled = false AND uo.role IN (` + strings.Join(placeholders, ", ") + `) AND u."activated" = true ORDER BY uo."createdAt" ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var recipients []EmailRecipient
	for rows.Next() {
		var recipient EmailRecipient
		if err := rows.Scan(&recipient.UserID, &recipient.Email, &recipient.Role); err != nil {
			return nil, err
		}
		recipients = append(recipients, recipient)
	}
	return recipients, rows.Err()
}

func (s *PostgresStore) ListReviews(ctx context.Context, orgID string, query ListQuery) (ListResult, error) {
	limit := query.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := query.Page * limit
	args := []any{orgID, limit + 1, offset}
	where := `WHERE "organizationId" = $1 AND "deletedAt" IS NULL`
	if strings.TrimSpace(query.Status) != "" {
		args = append(args, strings.TrimSpace(query.Status))
		where += fmt.Sprintf(` AND status = $%d`, len(args))
	}
	sqlQuery := `SELECT id, "organizationId", COALESCE("submitterUserId", ''), status, "requestedPublishDate", COALESCE(snapshot, ''), COALESCE("policySnapshot", ''), "createdAt", "updatedAt" FROM "PostReview" ` + where + ` ORDER BY "createdAt" DESC LIMIT $2 OFFSET $3`
	rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return ListResult{}, err
	}
	defer rows.Close()
	var reviews []Review
	for rows.Next() {
		review, err := scanReview(rows)
		if err != nil {
			return ListResult{}, err
		}
		reviews = append(reviews, review)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, err
	}
	hasMore := len(reviews) > limit
	if hasMore {
		reviews = reviews[:limit]
	}
	return ListResult{Object: "list", URL: "/reviews", HasMore: hasMore, Data: reviews}, nil
}

func (s *PostgresStore) ReviewByID(ctx context.Context, orgID string, reviewID string) (*Review, error) {
	const query = `SELECT id, "organizationId", COALESCE("submitterUserId", ''), status, "requestedPublishDate", COALESCE(snapshot, ''), COALESCE("policySnapshot", ''), "createdAt", "updatedAt", COALESCE("decisionReason", ''), COALESCE("decidedByUserId", ''), "decidedAt" FROM "PostReview" WHERE id = $1 AND "organizationId" = $2 AND "deletedAt" IS NULL LIMIT 1`
	review, err := scanReviewDetail(s.db.QueryRowContext(ctx, query, reviewID, orgID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	posts, err := s.reviewPosts(ctx, review.ID)
	if err != nil {
		return nil, err
	}
	review.Posts = posts
	return &review, nil
}

func (s *PostgresStore) ReviewEvents(ctx context.Context, orgID string, reviewID string) ([]ReviewEvent, error) {
	const query = `SELECT e.id, e."reviewId", e.type, COALESCE(e."actorUserId", ''), COALESCE(e.payload, ''), e."createdAt" FROM "PostReviewEvent" e JOIN "PostReview" r ON r.id = e."reviewId" WHERE e."reviewId" = $1 AND e."organizationId" = $2 AND r."deletedAt" IS NULL ORDER BY e."createdAt" ASC`
	rows, err := s.db.QueryContext(ctx, query, reviewID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []ReviewEvent
	for rows.Next() {
		var event ReviewEvent
		if err := rows.Scan(&event.ID, &event.ReviewID, &event.Type, &event.ActorID, &event.Payload, &event.CreatedAt); err != nil {
			return nil, err
		}
		event.Object = "post_review_event"
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *PostgresStore) RecordDecision(ctx context.Context, decision Decision) (Review, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Review{}, err
	}
	defer rollback(tx)

	const updateQuery = `UPDATE "PostReview" SET status = $3, "decisionReason" = NULLIF($4, ''), "decidedByUserId" = NULLIF($5, ''), "decidedAt" = $6, "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2 AND status = 'PENDING' AND "deletedAt" IS NULL RETURNING id, "organizationId", COALESCE("submitterUserId", ''), status, "requestedPublishDate", COALESCE(snapshot, ''), COALESCE("policySnapshot", ''), "createdAt", "updatedAt", COALESCE("decisionReason", ''), COALESCE("decidedByUserId", ''), "decidedAt"`
	review, err := scanReviewDetail(tx.QueryRowContext(ctx, updateQuery, decision.ReviewID, decision.OrganizationID, decision.Status, decision.Reason, decision.ActorUserID, decision.DecidedAt))
	if errors.Is(err, sql.ErrNoRows) {
		return Review{}, ErrReviewNotPending
	}
	if err != nil {
		return Review{}, err
	}
	eventType := decision.Status
	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO "PostReviewEvent" (id, "reviewId", "organizationId", "actorUserId", type, payload, "createdAt") VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, NOW())`,
		newID(),
		decision.ReviewID,
		decision.OrganizationID,
		decision.ActorUserID,
		eventType,
		fmt.Sprintf(`{"reason":%q}`, decision.Reason),
	)
	if err != nil {
		return Review{}, err
	}
	if err := tx.Commit(); err != nil {
		return Review{}, err
	}
	posts, err := s.reviewPosts(ctx, review.ID)
	if err != nil {
		return Review{}, err
	}
	review.Posts = posts
	return review, nil
}

func (s *PostgresStore) ReleasePosts(ctx context.Context, orgID string, postIDs []string, publishDate time.Time) error {
	if len(postIDs) == 0 {
		return ErrInvalidReview
	}
	placeholders := make([]string, 0, len(postIDs))
	args := []any{orgID}
	for _, postID := range postIDs {
		args = append(args, postID)
		placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)))
	}
	args = append(args, publishDate)
	publishDatePlaceholder := fmt.Sprintf("$%d", len(args))
	query := `WITH RECURSIVE thread AS (
		SELECT id FROM "Post" WHERE "organizationId" = $1 AND id IN (` + strings.Join(placeholders, ", ") + `) AND "deletedAt" IS NULL
		UNION ALL
		SELECT child.id FROM "Post" child JOIN thread parent ON child."parentPostId" = parent.id WHERE child."organizationId" = $1 AND child."deletedAt" IS NULL
	)
	UPDATE "Post" SET state = 'QUEUE', "publishDate" = ` + publishDatePlaceholder + `, error = NULL, "updatedAt" = NOW() WHERE id IN (SELECT id FROM thread)`
	_, err := s.db.ExecContext(ctx, query, args...)
	return err
}

func (s *PostgresStore) PendingEmails(ctx context.Context, limit int) ([]EmailJob, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	const query = `SELECT id, "recipientEmail", subject, html FROM "PostReviewEmail" WHERE status IN ('QUEUED', 'FAILED') AND attempts < 3 ORDER BY "createdAt" ASC LIMIT $1`
	rows, err := s.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []EmailJob
	for rows.Next() {
		var job EmailJob
		if err := rows.Scan(&job.ID, &job.To, &job.Subject, &job.HTML); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func (s *PostgresStore) MarkEmailSent(ctx context.Context, emailID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "PostReviewEmail" SET status = 'SENT', "sentAt" = NOW(), error = NULL, "updatedAt" = NOW() WHERE id = $1`, emailID)
	return err
}

func (s *PostgresStore) MarkEmailFailed(ctx context.Context, emailID string, message string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "PostReviewEmail" SET status = 'FAILED', attempts = attempts + 1, error = NULLIF($2, ''), "updatedAt" = NOW() WHERE id = $1`, emailID, trim(message, 1000))
	return err
}

func (s *PostgresStore) reviewPosts(ctx context.Context, reviewID string) ([]ReviewPost, error) {
	const query = `SELECT "postId", COALESCE("integrationId", ''), COALESCE("integrationName", ''), "providerIdentifier", COALESCE("group", ''), COALESCE(content, '') FROM "PostReviewPost" WHERE "reviewId" = $1 ORDER BY "createdAt" ASC`
	rows, err := s.db.QueryContext(ctx, query, reviewID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var posts []ReviewPost
	for rows.Next() {
		var post ReviewPost
		if err := rows.Scan(&post.PostID, &post.IntegrationID, &post.IntegrationName, &post.ProviderIdentifier, &post.Group, &post.Content); err != nil {
			return nil, err
		}
		posts = append(posts, post)
	}
	return posts, rows.Err()
}

type reviewScanner interface {
	Scan(dest ...any) error
}

func scanReview(scanner reviewScanner) (Review, error) {
	var review Review
	err := scanner.Scan(
		&review.ID,
		&review.OrganizationID,
		&review.SubmitterUserID,
		&review.Status,
		&review.RequestedPublishDate,
		&review.Snapshot,
		&review.PolicySnapshot,
		&review.CreatedAt,
		&review.UpdatedAt,
	)
	if err != nil {
		return Review{}, err
	}
	review.Object = "post_review"
	return review, nil
}

func scanReviewDetail(scanner reviewScanner) (Review, error) {
	var review Review
	var decidedAt sql.NullTime
	err := scanner.Scan(
		&review.ID,
		&review.OrganizationID,
		&review.SubmitterUserID,
		&review.Status,
		&review.RequestedPublishDate,
		&review.Snapshot,
		&review.PolicySnapshot,
		&review.CreatedAt,
		&review.UpdatedAt,
		&review.DecisionReason,
		&review.DecidedByUserID,
		&decidedAt,
	)
	if err != nil {
		return Review{}, err
	}
	review.Object = "post_review"
	if decidedAt.Valid {
		review.DecidedAt = &decidedAt.Time
	}
	return review, nil
}

func rollback(tx *sql.Tx) {
	if tx != nil {
		_ = tx.Rollback()
	}
}

func newID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(fmt.Sprintf("generate review id: %v", err))
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}

func trim(value string, max int) string {
	value = strings.TrimSpace(value)
	if len(value) <= max {
		return value
	}
	return value[:max]
}
