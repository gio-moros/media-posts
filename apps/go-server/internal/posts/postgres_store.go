package posts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type PostgresStore struct {
	db  *sql.DB
	now func() time.Time
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{
		db:  db,
		now: time.Now,
	}
}

func (s *PostgresStore) IntegrationByID(ctx context.Context, orgID string, integrationID string) (*Integration, error) {
	const query = `SELECT id, "organizationId", "providerIdentifier", name, COALESCE(picture, '') FROM "Integration" WHERE id = $1 AND "organizationId" = $2 AND "deletedAt" IS NULL AND disabled = false LIMIT 1`

	var integration Integration
	err := s.db.QueryRowContext(ctx, query, integrationID, orgID).Scan(
		&integration.ID,
		&integration.OrganizationID,
		&integration.ProviderIdentifier,
		&integration.Name,
		&integration.Picture,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &integration, nil
}

func (s *PostgresStore) ActiveIntegrations(ctx context.Context, orgID string) ([]Integration, error) {
	const query = `SELECT id, "organizationId", "providerIdentifier", name, COALESCE(picture, '') FROM "Integration" WHERE "organizationId" = $1 AND "deletedAt" IS NULL AND disabled = false AND "providerIdentifier" <> 'reddit' ORDER BY "createdAt" DESC`

	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var integrations []Integration
	for rows.Next() {
		var integration Integration
		if err := rows.Scan(
			&integration.ID,
			&integration.OrganizationID,
			&integration.ProviderIdentifier,
			&integration.Name,
			&integration.Picture,
		); err != nil {
			return nil, err
		}
		integrations = append(integrations, integration)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return integrations, nil
}

func (s *PostgresStore) UpsertPost(ctx context.Context, req UpsertPost) (PostRow, error) {
	const query = `INSERT INTO "Post" (id, state, "publishDate", "organizationId", "integrationId", content, delay, "group", "parentPostId", settings, image, "creationMethod", "intervalInDays", "approvedSubmitForOrder", "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10, $11, $12, $13, 'NO', NOW(), NOW()) ON CONFLICT (id) DO UPDATE SET state = EXCLUDED.state, "publishDate" = EXCLUDED."publishDate", "integrationId" = EXCLUDED."integrationId", content = EXCLUDED.content, delay = EXCLUDED.delay, "group" = EXCLUDED."group", "parentPostId" = EXCLUDED."parentPostId", settings = EXCLUDED.settings, image = EXCLUDED.image, "creationMethod" = EXCLUDED."creationMethod", "intervalInDays" = EXCLUDED."intervalInDays", "lastMessageId" = NULL, "submittedForOrderId" = NULL, "updatedAt" = NOW() RETURNING id`

	var interval any
	if req.IntervalInDays != nil {
		interval = *req.IntervalInDays
	}

	var id string
	err := s.db.QueryRowContext(
		ctx,
		query,
		req.ID,
		req.State,
		req.PublishDate,
		req.OrganizationID,
		req.IntegrationID,
		req.Content,
		req.Delay,
		req.Group,
		req.ParentPostID,
		req.Settings,
		req.Image,
		req.CreationMethod,
		interval,
	).Scan(&id)
	if err != nil {
		return PostRow{}, err
	}

	return PostRow{ID: id}, nil
}

func (s *PostgresStore) CalendarPosts(ctx context.Context, orgID string, query CalendarQuery) ([]PostRow, error) {
	const sqlQuery = `SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, '') FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 AND p."publishDate" >= $2 AND p."publishDate" <= $3 ORDER BY p."publishDate" ASC`

	startDate, err := parsePostizDate(query.StartDate)
	if err != nil {
		return nil, err
	}
	endDate, err := parsePostizDate(query.EndDate)
	if err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, sqlQuery, orgID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanPostRows(rows)
}

func (s *PostgresStore) ListPosts(ctx context.Context, orgID string, query ListQuery) (ListResult, error) {
	page := query.Page
	limit := query.Limit
	if limit == 0 {
		limit = 20
	}
	offset := page * limit

	const listQuery = `SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, '') FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL AND p."intervalInDays" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 AND p.state IN ('QUEUE', 'DRAFT', 'PUBLISHED', 'ERROR') AND p."publishDate" >= $2 ORDER BY p."publishDate" ASC LIMIT $3 OFFSET $4`
	const countQuery = `SELECT COUNT(*) FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL AND p."intervalInDays" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 AND p.state IN ('QUEUE', 'DRAFT', 'PUBLISHED', 'ERROR') AND p."publishDate" >= $2`

	now := s.now().UTC()
	rows, err := s.db.QueryContext(ctx, listQuery, orgID, now, limit, offset)
	if err != nil {
		return ListResult{}, err
	}
	posts, err := scanPostRows(rows)
	if err != nil {
		return ListResult{}, err
	}

	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, orgID, now).Scan(&total); err != nil {
		return ListResult{}, err
	}

	return ListResult{
		Posts:   posts,
		Total:   total,
		Page:    page,
		Limit:   limit,
		HasMore: offset+len(posts) < total,
	}, nil
}

func (s *PostgresStore) OldPosts(ctx context.Context, orgID string, date string) ([]PostRow, error) {
	oldestDate, err := parsePostizDate(date)
	if err != nil {
		return nil, err
	}

	const query = `SELECT p.id, p.content, p."publishDate", p."releaseURL", p.state, i.id, i.name, i."providerIdentifier", COALESCE(i.picture, ''), i.type FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."publishDate" <= $2 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL AND i."deletedAt" IS NULL AND i.disabled = false AND i."refreshNeeded" = false AND i."inBetweenSteps" = false ORDER BY p."publishDate" DESC`

	rows, err := s.db.QueryContext(ctx, query, orgID, oldestDate)
	if err != nil {
		return nil, err
	}
	return scanOldPostRows(rows)
}

func (s *PostgresStore) PostsByGroup(ctx context.Context, orgID string, group string) ([]PostRow, error) {
	const query = `SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", p.delay, p."integrationId", COALESCE(p."parentPostId", ''), COALESCE(p.image, ''), COALESCE(p.settings, ''), p."approvedSubmitForOrder", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, ''), COALESCE((SELECT json_agg(json_build_object('tag', json_build_object('id', t.id, 'name', t.name, 'color', t.color, 'orgId', t."orgId"))) FROM "TagsPosts" tp JOIN "Tags" t ON t.id = tp."tagId" WHERE tp."postId" = p.id AND t."deletedAt" IS NULL), '[]'::json)::text, COALESCE(p.error, '') FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."group" = $2 AND p."deletedAt" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 ORDER BY p."parentPostId" NULLS FIRST, p."createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, orgID, group)
	if err != nil {
		return nil, err
	}

	return scanDetailPostRows(rows)
}

func (s *PostgresStore) PostThreadByID(ctx context.Context, orgID string, postID string) ([]PostRow, error) {
	const query = `WITH RECURSIVE thread AS (SELECT * FROM "Post" WHERE id = $2 AND "organizationId" = $1 AND "deletedAt" IS NULL UNION ALL SELECT child.* FROM "Post" child JOIN thread parent ON child."parentPostId" = parent.id WHERE child."deletedAt" IS NULL) SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", p.delay, p."integrationId", COALESCE(p."parentPostId", ''), COALESCE(p.image, ''), COALESCE(p.settings, ''), p."approvedSubmitForOrder", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, ''), COALESCE((SELECT json_agg(json_build_object('tag', json_build_object('id', t.id, 'name', t.name, 'color', t.color, 'orgId', t."orgId"))) FROM "TagsPosts" tp JOIN "Tags" t ON t.id = tp."tagId" WHERE tp."postId" = p.id AND t."deletedAt" IS NULL), '[]'::json)::text, COALESCE(p.error, '') FROM thread p JOIN "Integration" i ON i.id = p."integrationId" WHERE i."deletedAt" IS NULL AND i."organizationId" = $1 ORDER BY p."parentPostId" NULLS FIRST, p."createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, orgID, postID)
	if err != nil {
		return nil, err
	}

	return scanDetailPostRows(rows)
}

func (s *PostgresStore) ErrorsByPostIDs(ctx context.Context, postIDs []string) ([]PostError, error) {
	if len(postIDs) == 0 {
		return []PostError{}, nil
	}

	placeholders := make([]string, 0, len(postIDs))
	args := make([]any, 0, len(postIDs))
	for index, id := range postIDs {
		placeholders = append(placeholders, fmt.Sprintf("$%d", index+1))
		args = append(args, id)
	}

	query := `SELECT message, platform, body, "createdAt" FROM "Errors" WHERE "postId" IN (` + strings.Join(placeholders, ", ") + `) ORDER BY "createdAt" DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var errors []PostError
	for rows.Next() {
		var row PostError
		if err := rows.Scan(&row.Message, &row.Platform, &row.Body, &row.CreatedAt); err != nil {
			return nil, err
		}
		errors = append(errors, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return errors, nil
}

func (s *PostgresStore) PublicPostThreadByID(ctx context.Context, postID string) ([]PostRow, error) {
	const query = `WITH RECURSIVE thread AS (SELECT * FROM "Post" WHERE id = $1 AND "deletedAt" IS NULL UNION ALL SELECT child.* FROM "Post" child JOIN thread parent ON child."parentPostId" = parent.id WHERE child."deletedAt" IS NULL) SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", p.delay, p."integrationId", COALESCE(p."parentPostId", ''), COALESCE(p.image, ''), COALESCE(p.settings, ''), p."approvedSubmitForOrder", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, ''), COALESCE(i.profile, '') FROM thread p JOIN "Integration" i ON i.id = p."integrationId" WHERE i."deletedAt" IS NULL ORDER BY p."parentPostId" NULLS FIRST, p."createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, postID)
	if err != nil {
		return nil, err
	}
	return scanPreviewPostRows(rows)
}

func (s *PostgresStore) DeletePostGroup(ctx context.Context, orgID string, group string) (*DeletedPost, error) {
	const deleteQuery = `UPDATE "Post" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE "organizationId" = $1 AND "group" = $2`
	const rootQuery = `SELECT id FROM "Post" WHERE "organizationId" = $1 AND "group" = $2 AND "parentPostId" IS NULL ORDER BY "createdAt" ASC LIMIT 1`

	if _, err := s.db.ExecContext(ctx, deleteQuery, orgID, group); err != nil {
		return nil, err
	}

	var deleted DeletedPost
	err := s.db.QueryRowContext(ctx, rootQuery, orgID, group).Scan(&deleted.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &deleted, nil
}

func (s *PostgresStore) ChangePostDate(ctx context.Context, orgID string, postID string, date time.Time, action string) (PostRow, error) {
	const query = `UPDATE "Post" p SET "publishDate" = $3, state = CASE WHEN $4 = 'schedule' THEN CASE WHEN existing.state = 'DRAFT' THEN 'DRAFT' ELSE 'QUEUE' END ELSE p.state END, "releaseId" = CASE WHEN $4 = 'schedule' THEN NULL ELSE p."releaseId" END, "releaseURL" = CASE WHEN $4 = 'schedule' THEN NULL ELSE p."releaseURL" END, "updatedAt" = NOW() FROM "Post" existing JOIN "Integration" i ON i.id = existing."integrationId" WHERE p.id = existing.id AND existing."organizationId" = $1 AND existing.id = $2 AND existing."deletedAt" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 RETURNING p.id, p.state, p."publishDate", p."integrationId", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, '')`

	var post PostRow
	err := s.db.QueryRowContext(ctx, query, orgID, postID, date, action).Scan(
		&post.ID,
		&post.State,
		&post.PublishDate,
		&post.IntegrationID,
		&post.Integration.ID,
		&post.Integration.ProviderIdentifier,
		&post.Integration.Name,
		&post.Integration.Picture,
	)
	if err != nil {
		return PostRow{}, err
	}
	return post, nil
}

func (s *PostgresStore) ChangePostStatus(ctx context.Context, orgID string, postID string, state string) (PostRow, error) {
	const query = `UPDATE "Post" p SET state = $3, "updatedAt" = NOW() FROM "Integration" i WHERE i.id = p."integrationId" AND p."organizationId" = $1 AND p.id = $2 AND p."deletedAt" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 RETURNING p.id, p.state, p."integrationId", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, '')`

	var post PostRow
	err := s.db.QueryRowContext(ctx, query, orgID, postID, state).Scan(
		&post.ID,
		&post.State,
		&post.IntegrationID,
		&post.Integration.ID,
		&post.Integration.ProviderIdentifier,
		&post.Integration.Name,
		&post.Integration.Picture,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return PostRow{}, ErrInvalidPost
	}
	if err != nil {
		return PostRow{}, err
	}
	return post, nil
}

func (s *PostgresStore) UpdateReleaseID(ctx context.Context, orgID string, postID string, releaseID string) (PostRow, error) {
	const query = `UPDATE "Post" SET "releaseId" = $3, "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1 AND "releaseId" = 'missing' RETURNING id, "releaseId"`

	var post PostRow
	var updatedReleaseID string
	if err := s.db.QueryRowContext(ctx, query, orgID, postID, releaseID).Scan(&post.ID, &updatedReleaseID); err != nil {
		return PostRow{}, err
	}
	post.ReleaseID = &updatedReleaseID
	return post, nil
}

func (s *PostgresStore) Tags(ctx context.Context, orgID string) ([]Tag, error) {
	const query = `SELECT id, name, color, "orgId", "createdAt", "updatedAt", "deletedAt" FROM "Tags" WHERE "orgId" = $1 AND "deletedAt" IS NULL ORDER BY "createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	return scanTagRows(rows)
}

func (s *PostgresStore) CreateTag(ctx context.Context, orgID string, req TagRequest) (Tag, error) {
	const query = `INSERT INTO "Tags" ("orgId", name, color, "createdAt", "updatedAt") VALUES ($1, $2, $3, NOW(), NOW()) RETURNING id, name, color, "orgId", "createdAt", "updatedAt", "deletedAt"`

	return scanTag(s.db.QueryRowContext(ctx, query, orgID, req.Name, req.Color))
}

func (s *PostgresStore) EditTag(ctx context.Context, orgID string, id string, req TagRequest) (Tag, error) {
	const query = `UPDATE "Tags" SET name = $3, color = $4, "updatedAt" = NOW() WHERE id = $1 AND "orgId" = $2 AND "deletedAt" IS NULL RETURNING id, name, color, "orgId", "createdAt", "updatedAt", "deletedAt"`

	return scanTag(s.db.QueryRowContext(ctx, query, id, orgID, req.Name, req.Color))
}

func (s *PostgresStore) DeleteTag(ctx context.Context, orgID string, id string) (Tag, error) {
	const query = `UPDATE "Tags" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "orgId" = $2 RETURNING id, name, color, "orgId", "createdAt", "updatedAt", "deletedAt"`

	return scanTag(s.db.QueryRowContext(ctx, query, id, orgID))
}

func scanPostRows(rows *sql.Rows) ([]PostRow, error) {
	defer rows.Close()

	var posts []PostRow
	for rows.Next() {
		var post PostRow
		var releaseURL sql.NullString
		var releaseID sql.NullString
		var interval sql.NullInt64
		if err := rows.Scan(
			&post.ID,
			&post.Content,
			&post.PublishDate,
			&releaseURL,
			&releaseID,
			&post.State,
			&interval,
			&post.Group,
			&post.CreationMethod,
			&post.Integration.ID,
			&post.Integration.ProviderIdentifier,
			&post.Integration.Name,
			&post.Integration.Picture,
		); err != nil {
			return nil, err
		}
		if releaseURL.Valid {
			post.ReleaseURL = &releaseURL.String
		}
		if releaseID.Valid {
			post.ReleaseID = &releaseID.String
		}
		if interval.Valid {
			value := int(interval.Int64)
			post.IntervalInDays = &value
		}
		post.Tags = []any{}
		posts = append(posts, post)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return posts, nil
}

func scanOldPostRows(rows *sql.Rows) ([]PostRow, error) {
	defer rows.Close()

	var posts []PostRow
	for rows.Next() {
		var post PostRow
		var releaseURL sql.NullString
		if err := rows.Scan(
			&post.ID,
			&post.Content,
			&post.PublishDate,
			&releaseURL,
			&post.State,
			&post.Integration.ID,
			&post.Integration.Name,
			&post.Integration.ProviderIdentifier,
			&post.Integration.Picture,
			&post.Integration.Type,
		); err != nil {
			return nil, err
		}
		if releaseURL.Valid {
			post.ReleaseURL = &releaseURL.String
		}
		post.Tags = []any{}
		posts = append(posts, post)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return posts, nil
}

func scanPreviewPostRows(rows *sql.Rows) ([]PostRow, error) {
	defer rows.Close()

	var posts []PostRow
	for rows.Next() {
		var post PostRow
		var releaseURL sql.NullString
		var releaseID sql.NullString
		var interval sql.NullInt64
		if err := rows.Scan(
			&post.ID,
			&post.Content,
			&post.PublishDate,
			&releaseURL,
			&releaseID,
			&post.State,
			&interval,
			&post.Group,
			&post.CreationMethod,
			&post.Delay,
			&post.IntegrationID,
			&post.ParentPostID,
			&post.Image,
			&post.Settings,
			&post.ApprovedSubmitMode,
			&post.Integration.ID,
			&post.Integration.ProviderIdentifier,
			&post.Integration.Name,
			&post.Integration.Picture,
			&post.Integration.Profile,
		); err != nil {
			return nil, err
		}
		if releaseURL.Valid {
			post.ReleaseURL = &releaseURL.String
		}
		if releaseID.Valid {
			post.ReleaseID = &releaseID.String
		}
		if interval.Valid {
			value := int(interval.Int64)
			post.IntervalInDays = &value
		}
		post.Tags = []any{}
		posts = append(posts, post)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return posts, nil
}

func scanTagRows(rows *sql.Rows) ([]Tag, error) {
	defer rows.Close()

	var tags []Tag
	for rows.Next() {
		tag, err := scanTag(rows)
		if err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tags, nil
}

type tagScanner interface {
	Scan(dest ...any) error
}

func scanTag(scanner tagScanner) (Tag, error) {
	var tag Tag
	var deletedAt sql.NullTime
	if err := scanner.Scan(
		&tag.ID,
		&tag.Name,
		&tag.Color,
		&tag.OrgID,
		&tag.CreatedAt,
		&tag.UpdatedAt,
		&deletedAt,
	); err != nil {
		return Tag{}, err
	}
	if deletedAt.Valid {
		tag.DeletedAt = &deletedAt.Time
	}
	return tag, nil
}

func scanDetailPostRows(rows *sql.Rows) ([]PostRow, error) {
	defer rows.Close()

	var posts []PostRow
	for rows.Next() {
		var post PostRow
		var releaseURL sql.NullString
		var releaseID sql.NullString
		var interval sql.NullInt64
		var tagsRaw string
		if err := rows.Scan(
			&post.ID,
			&post.Content,
			&post.PublishDate,
			&releaseURL,
			&releaseID,
			&post.State,
			&interval,
			&post.Group,
			&post.CreationMethod,
			&post.Delay,
			&post.IntegrationID,
			&post.ParentPostID,
			&post.Image,
			&post.Settings,
			&post.ApprovedSubmitMode,
			&post.Integration.ID,
			&post.Integration.ProviderIdentifier,
			&post.Integration.Name,
			&post.Integration.Picture,
			&tagsRaw,
			&post.Error,
		); err != nil {
			return nil, err
		}
		if releaseURL.Valid {
			post.ReleaseURL = &releaseURL.String
		}
		if releaseID.Valid {
			post.ReleaseID = &releaseID.String
		}
		if interval.Valid {
			value := int(interval.Int64)
			post.IntervalInDays = &value
		}
		if err := json.Unmarshal([]byte(tagsRaw), &post.Tags); err != nil {
			return nil, err
		}
		if post.Tags == nil {
			post.Tags = []any{}
		}
		posts = append(posts, post)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return posts, nil
}
