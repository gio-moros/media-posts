package worker

import (
	"context"
	"database/sql"
	"errors"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) FirstPost(ctx context.Context, orgID string, postID string) (*WorkflowPost, error) {
	const query = `SELECT p.id, p."organizationId", p.content, p.state, p."publishDate", i.id, i."organizationId", i."providerIdentifier", i.name, i.disabled, i."refreshNeeded" FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p.id = $1 AND p."organizationId" = $2 AND p."deletedAt" IS NULL LIMIT 1`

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
	const query = `WITH RECURSIVE thread AS (SELECT * FROM "Post" WHERE id = $2 AND "organizationId" = $1 AND "deletedAt" IS NULL UNION ALL SELECT child.* FROM "Post" child JOIN thread parent ON child."parentPostId" = parent.id WHERE child."deletedAt" IS NULL) SELECT p.id, p."organizationId", p.content, p.state, p."publishDate", i.id, i."organizationId", i."providerIdentifier", i.name, i.disabled, i."refreshNeeded" FROM thread p JOIN "Integration" i ON i.id = p."integrationId" WHERE i."deletedAt" IS NULL AND i."organizationId" = $1 ORDER BY p."parentPostId" NULLS FIRST, p."createdAt" ASC`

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

func (s *PostgresStore) MarkPostPublished(ctx context.Context, postID string, releaseID string, releaseURL string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "Post" SET state = 'PUBLISHED', "releaseId" = $2, "releaseURL" = $3, "updatedAt" = NOW() WHERE id = $1`, postID, releaseID, releaseURL)
	return err
}

func (s *PostgresStore) ChangePostState(ctx context.Context, postID string, state string, message string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "Post" SET state = $2, error = NULLIF($3, ''), "updatedAt" = NOW() WHERE id = $1`, postID, state, message)
	return err
}

type workflowPostScanner interface {
	Scan(dest ...any) error
}

func scanWorkflowPost(scanner workflowPostScanner) (WorkflowPost, error) {
	var post WorkflowPost
	err := scanner.Scan(
		&post.ID,
		&post.OrganizationID,
		&post.Content,
		&post.State,
		&post.PublishDate,
		&post.Integration.ID,
		&post.Integration.OrganizationID,
		&post.Integration.ProviderIdentifier,
		&post.Integration.Name,
		&post.Integration.Disabled,
		&post.Integration.RefreshNeeded,
	)
	if err != nil {
		return WorkflowPost{}, err
	}
	return post, nil
}
