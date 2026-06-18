package worker

import (
	"context"
	"database/sql"
	"errors"
)

type PostgresStore struct {
	db *sql.DB
}

const defaultIntegrationTokenExpiresInSeconds = 999999999

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) FirstPost(ctx context.Context, orgID string, postID string) (*WorkflowPost, error) {
	const query = `SELECT p.id, p."organizationId", p.content, p.state, p."publishDate", p."intervalInDays", i.id, i."internalId", i."organizationId", i."providerIdentifier", i.name, i.token, i."refreshToken", i.disabled, i."refreshNeeded" FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p.id = $1 AND p."organizationId" = $2 AND p."deletedAt" IS NULL LIMIT 1`

	post, err := scanWorkflowPost(s.db.QueryRowContext(ctx, query, postID, orgID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &post, nil
}

func (s *PostgresStore) PostThread(ctx context.Context, orgID string, postID string) ([]WorkflowPost, error) {
	const query = `WITH RECURSIVE thread AS (SELECT * FROM "Post" WHERE id = $2 AND "organizationId" = $1 AND "deletedAt" IS NULL UNION ALL SELECT child.* FROM "Post" child JOIN thread parent ON child."parentPostId" = parent.id WHERE child."deletedAt" IS NULL) SELECT p.id, p."organizationId", p.content, p.state, p."publishDate", p."intervalInDays", i.id, i."internalId", i."organizationId", i."providerIdentifier", i.name, i.token, i."refreshToken", i.disabled, i."refreshNeeded" FROM thread p JOIN "Integration" i ON i.id = p."integrationId" WHERE i."deletedAt" IS NULL AND i."organizationId" = $1 ORDER BY p."parentPostId" NULLS FIRST, p."createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, orgID, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var posts []WorkflowPost
	for rows.Next() {
		post, err := scanWorkflowPost(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, post)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return posts, nil
}

func (s *PostgresStore) UpdateIntegrationToken(ctx context.Context, orgID string, integrationID string, token WorkflowIntegrationToken) error {
	expiresIn := defaultIntegrationTokenExpiresInSeconds
	if token.ExpiresInSeconds != nil {
		expiresIn = *token.ExpiresInSeconds
	}
	if expiresIn > 0 {
		_, err := s.db.ExecContext(
			ctx,
			`UPDATE "Integration" SET token = $3, "refreshToken" = COALESCE(NULLIF($4, ''), "refreshToken"), "tokenExpiration" = NOW() + ($5 * INTERVAL '1 second'), "refreshNeeded" = false, "inBetweenSteps" = false, "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2`,
			integrationID,
			orgID,
			token.AccessToken,
			token.RefreshToken,
			expiresIn,
		)
		return err
	}

	_, err := s.db.ExecContext(
		ctx,
		`UPDATE "Integration" SET token = $3, "refreshToken" = COALESCE(NULLIF($4, ''), "refreshToken"), "refreshNeeded" = false, "inBetweenSteps" = false, "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2`,
		integrationID,
		orgID,
		token.AccessToken,
		token.RefreshToken,
	)
	return err
}

func (s *PostgresStore) MarkPostPublished(ctx context.Context, postID string, releaseID string, releaseURL string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "Post" SET state = 'PUBLISHED', "releaseId" = $2, "releaseURL" = $3, "updatedAt" = NOW() WHERE id = $1`, postID, releaseID, releaseURL)
	return err
}

func (s *PostgresStore) ChangePostState(ctx context.Context, postID string, state string, message string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "Post" SET state = $2, error = NULLIF($3, ''), "updatedAt" = NOW() WHERE id = $1`, postID, state, message)
	return err
}

func (s *PostgresStore) CreateNotification(ctx context.Context, orgID string, content string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO "Notifications" ("organizationId", content, "createdAt", "updatedAt") VALUES ($1, $2, NOW(), NOW())`, orgID, content)
	return err
}

func (s *PostgresStore) NotificationEmailRecipients(ctx context.Context, orgID string, notificationType WorkflowNotificationType) ([]WorkflowEmailRecipient, error) {
	const query = `SELECT u.email FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = $1 AND uo.disabled = false AND ($2 = 'info' OR ($2 = 'success' AND u."sendSuccessEmails" = true) OR ($2 = 'fail' AND u."sendFailureEmails" = true) OR ($2 = 'streak' AND u."sendStreakEmails" = true)) ORDER BY uo."createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, orgID, string(notificationType))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recipients []WorkflowEmailRecipient
	for rows.Next() {
		var recipient WorkflowEmailRecipient
		if err := rows.Scan(&recipient.Email); err != nil {
			return nil, err
		}
		recipients = append(recipients, recipient)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return recipients, nil
}

func (s *PostgresStore) ApprovedForPublish(ctx context.Context, orgID string, postID string) (bool, error) {
	const query = `SELECT EXISTS (
		SELECT 1
		FROM "PostReviewPost" rp
		JOIN "PostReview" r ON r.id = rp."reviewId"
		WHERE rp."postId" = $1
		  AND r."organizationId" = $2
		  AND r.status = 'APPROVED'
		  AND r."deletedAt" IS NULL
	)`

	var approved bool
	if err := s.db.QueryRowContext(ctx, query, postID, orgID).Scan(&approved); err != nil {
		return false, err
	}
	return approved, nil
}

func (s *PostgresStore) SetOrganizationStreak(ctx context.Context, orgID string, action WorkflowStreakAction) error {
	switch action {
	case WorkflowStreakStart:
		_, err := s.db.ExecContext(ctx, `UPDATE "Organization" SET "streakSince" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "streakSince" IS NULL`, orgID)
		return err
	case WorkflowStreakEnd:
		_, err := s.db.ExecContext(ctx, `UPDATE "Organization" SET "streakSince" = NULL, "updatedAt" = NOW() WHERE id = $1`, orgID)
		return err
	default:
		return nil
	}
}

func (s *PostgresStore) WebhooksForIntegration(ctx context.Context, orgID string, integrationID string) ([]WorkflowWebhook, error) {
	const query = `SELECT w.id, w.url FROM "Webhooks" w WHERE w."organizationId" = $1 AND w."deletedAt" IS NULL AND (NOT EXISTS (SELECT 1 FROM "IntegrationsWebhooks" iw WHERE iw."webhookId" = w.id) OR EXISTS (SELECT 1 FROM "IntegrationsWebhooks" iw WHERE iw."webhookId" = w.id AND iw."integrationId" = $2)) ORDER BY w."createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, orgID, integrationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var webhooks []WorkflowWebhook
	for rows.Next() {
		var webhook WorkflowWebhook
		if err := rows.Scan(&webhook.ID, &webhook.URL); err != nil {
			return nil, err
		}
		webhooks = append(webhooks, webhook)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return webhooks, nil
}

func (s *PostgresStore) WebhookPayloadByPostID(ctx context.Context, orgID string, postID string) ([]WorkflowWebhookPost, error) {
	const query = `SELECT p.id, p.content, p."publishDate", p."releaseURL", p.state, i.id, i.name, i."providerIdentifier", i.picture, i.type FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p.id = $1 AND p."organizationId" = $2 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL`

	rows, err := s.db.QueryContext(ctx, query, postID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var payload []WorkflowWebhookPost
	for rows.Next() {
		var post WorkflowWebhookPost
		var releaseURL sql.NullString
		var picture sql.NullString
		var integrationType sql.NullString
		if err := rows.Scan(
			&post.ID,
			&post.Content,
			&post.PublishDate,
			&releaseURL,
			&post.State,
			&post.Integration.ID,
			&post.Integration.Name,
			&post.Integration.ProviderIdentifier,
			&picture,
			&integrationType,
		); err != nil {
			return nil, err
		}
		if releaseURL.Valid {
			post.ReleaseURL = &releaseURL.String
		}
		if picture.Valid {
			post.Integration.Picture = &picture.String
		}
		if integrationType.Valid {
			post.Integration.Type = integrationType.String
		}
		payload = append(payload, post)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return payload, nil
}

type workflowPostScanner interface {
	Scan(dest ...any) error
}

func scanWorkflowPost(scanner workflowPostScanner) (WorkflowPost, error) {
	var post WorkflowPost
	var interval sql.NullInt64
	var token sql.NullString
	var refreshToken sql.NullString
	err := scanner.Scan(
		&post.ID,
		&post.OrganizationID,
		&post.Content,
		&post.State,
		&post.PublishDate,
		&interval,
		&post.Integration.ID,
		&post.Integration.InternalID,
		&post.Integration.OrganizationID,
		&post.Integration.ProviderIdentifier,
		&post.Integration.Name,
		&token,
		&refreshToken,
		&post.Integration.Disabled,
		&post.Integration.RefreshNeeded,
	)
	if err != nil {
		return WorkflowPost{}, err
	}
	if interval.Valid {
		value := int(interval.Int64)
		post.IntervalInDays = &value
	}
	if token.Valid {
		post.Integration.Token = token.String
	}
	if refreshToken.Valid {
		post.Integration.RefreshToken = refreshToken.String
	}
	return post, nil
}
