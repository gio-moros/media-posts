package admin

import (
	"context"
	"database/sql"
	"encoding/json"
)

const (
	unknownListToken  = "An unknown error occurred"
	unknownStatsToken = `"message":"Unknown Error"`
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) ListErrors(ctx context.Context, params ListErrorsParams) (ErrorsResponse, error) {
	page := params.Page
	if page < 0 {
		page = 0
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	offset := page * limit

	const countQuery = `SELECT COUNT(*) FROM "Errors" e JOIN "Organization" o ON o.id = e."organizationId" WHERE ($1 = '' OR e.platform = $1) AND ($2 = '' OR EXISTS (SELECT 1 FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = o.id AND u.email ILIKE '%' || $2 || '%'))`
	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, params.Platform, params.Email).Scan(&total); err != nil {
		return ErrorsResponse{}, err
	}

	const query = `SELECT e.id, e.message, e.platform, e."organizationId", e."postId", e.body, e."createdAt", e."updatedAt", o.id, o.name, COALESCE((SELECT json_agg(json_build_object('user', json_build_object('id', u.id, 'email', u.email, 'name', u.name))) FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = o.id), '[]'::json)::text, p.id, p.content FROM "Errors" e JOIN "Organization" o ON o.id = e."organizationId" JOIN "Post" p ON p.id = e."postId" WHERE ($1 = '' OR e.platform = $1) AND ($2 = '' OR EXISTS (SELECT 1 FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = o.id AND u.email ILIKE '%' || $2 || '%')) ORDER BY CASE WHEN $3::boolean AND e.message LIKE '%' || $4 || '%' THEN 0 ELSE 1 END, e."createdAt" DESC LIMIT $5 OFFSET $6`

	rows, err := s.db.QueryContext(ctx, query, params.Platform, params.Email, params.UnknownFirst, unknownListToken, limit, offset)
	if err != nil {
		return ErrorsResponse{}, err
	}
	items, err := scanErrorRows(rows)
	if err != nil {
		return ErrorsResponse{}, err
	}
	return ErrorsResponse{
		Items:   items,
		Total:   total,
		Page:    page,
		Limit:   limit,
		HasMore: offset+len(items) < total,
	}, nil
}

func (s *PostgresStore) ListPlatforms(ctx context.Context) ([]string, error) {
	const query = `SELECT DISTINCT platform FROM "Errors" ORDER BY platform ASC`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []string
	for rows.Next() {
		var platform string
		if err := rows.Scan(&platform); err != nil {
			return nil, err
		}
		result = append(result, platform)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *PostgresStore) Stats(ctx context.Context, params StatsParams) (StatsResponse, error) {
	errorsBlock, err := s.errorsStats(ctx, params)
	if err != nil {
		return StatsResponse{}, err
	}
	postsBlock, err := s.postsStats(ctx, params)
	if err != nil {
		return StatsResponse{}, err
	}
	connectedBlock, err := s.connectedStats(ctx, params)
	if err != nil {
		return StatsResponse{}, err
	}
	return StatsResponse{
		From:      params.From.UTC().Format("2006-01-02T15:04:05.000Z"),
		To:        params.To.UTC().Format("2006-01-02T15:04:05.000Z"),
		Errors:    errorsBlock,
		Posts:     postsBlock,
		Connected: connectedBlock,
	}, nil
}

func (s *PostgresStore) errorsStats(ctx context.Context, params StatsParams) (StatsBlock, error) {
	const totalQuery = `SELECT COUNT(*) FROM "Errors" WHERE "createdAt" >= $1 AND "createdAt" <= $2 AND ($3::boolean = false OR message LIKE '%' || $4 || '%')`
	var total int
	if err := s.db.QueryRowContext(ctx, totalQuery, params.From, params.To, params.UnknownOnly, unknownStatsToken).Scan(&total); err != nil {
		return StatsBlock{}, err
	}
	const groupedQuery = `SELECT platform, COUNT(*) FROM "Errors" WHERE "createdAt" >= $1 AND "createdAt" <= $2 AND ($3::boolean = false OR message LIKE '%' || $4 || '%') GROUP BY platform ORDER BY COUNT(*) DESC, platform ASC`
	rows, err := s.db.QueryContext(ctx, groupedQuery, params.From, params.To, params.UnknownOnly, unknownStatsToken)
	if err != nil {
		return StatsBlock{}, err
	}
	perSocial, err := scanPerSocialRows(rows)
	if err != nil {
		return StatsBlock{}, err
	}
	return StatsBlock{Total: total, PerSocial: perSocial}, nil
}

func (s *PostgresStore) postsStats(ctx context.Context, params StatsParams) (StatsBlock, error) {
	const totalQuery = `SELECT COUNT(*) FROM "Post" p WHERE p.state = 'PUBLISHED' AND p."parentPostId" IS NULL AND p."deletedAt" IS NULL AND p."publishDate" >= $1 AND p."publishDate" <= $2`
	var total int
	if err := s.db.QueryRowContext(ctx, totalQuery, params.From, params.To).Scan(&total); err != nil {
		return StatsBlock{}, err
	}
	const groupedQuery = `SELECT COALESCE(i."providerIdentifier", 'unknown') AS provider, COUNT(*) FROM "Post" p LEFT JOIN "Integration" i ON i.id = p."integrationId" WHERE p.state = 'PUBLISHED' AND p."parentPostId" IS NULL AND p."deletedAt" IS NULL AND p."publishDate" >= $1 AND p."publishDate" <= $2 GROUP BY COALESCE(i."providerIdentifier", 'unknown') ORDER BY COUNT(*) DESC, provider ASC`
	rows, err := s.db.QueryContext(ctx, groupedQuery, params.From, params.To)
	if err != nil {
		return StatsBlock{}, err
	}
	perSocial, err := scanPerSocialRows(rows)
	if err != nil {
		return StatsBlock{}, err
	}
	return StatsBlock{Total: total, PerSocial: perSocial}, nil
}

func (s *PostgresStore) connectedStats(ctx context.Context, params StatsParams) (StatsBlock, error) {
	const totalQuery = `SELECT COUNT(*) FROM "Integration" WHERE "deletedAt" IS NULL AND "createdAt" >= $1 AND "createdAt" <= $2`
	var total int
	if err := s.db.QueryRowContext(ctx, totalQuery, params.From, params.To).Scan(&total); err != nil {
		return StatsBlock{}, err
	}
	const groupedQuery = `SELECT "providerIdentifier", COUNT(*) FROM "Integration" WHERE "deletedAt" IS NULL AND "createdAt" >= $1 AND "createdAt" <= $2 GROUP BY "providerIdentifier" ORDER BY COUNT(*) DESC, "providerIdentifier" ASC`
	rows, err := s.db.QueryContext(ctx, groupedQuery, params.From, params.To)
	if err != nil {
		return StatsBlock{}, err
	}
	perSocial, err := scanPerSocialRows(rows)
	if err != nil {
		return StatsBlock{}, err
	}
	return StatsBlock{Total: total, PerSocial: perSocial}, nil
}

func scanErrorRows(rows *sql.Rows) ([]ErrorRow, error) {
	defer rows.Close()

	var result []ErrorRow
	for rows.Next() {
		row, err := scanErrorRow(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

type errorScanner interface {
	Scan(dest ...any) error
}

func scanErrorRow(scanner errorScanner) (ErrorRow, error) {
	var row ErrorRow
	var usersJSON string
	var userRows []ErrorOrganizationUser
	if err := scanner.Scan(
		&row.ID,
		&row.Message,
		&row.Platform,
		&row.OrganizationID,
		&row.PostID,
		&row.Body,
		&row.CreatedAt,
		&row.UpdatedAt,
		&row.Organization.ID,
		&row.Organization.Name,
		&usersJSON,
		&row.Post.ID,
		&row.Post.Content,
	); err != nil {
		return ErrorRow{}, err
	}
	if err := json.Unmarshal([]byte(usersJSON), &userRows); err != nil {
		return ErrorRow{}, err
	}
	for index := range userRows {
		if userRows[index].User.Name != nil && *userRows[index].User.Name == "" {
			userRows[index].User.Name = nil
		}
	}
	row.Organization.Users = userRows
	return row, nil
}

func scanPerSocialRows(rows *sql.Rows) ([]PerSocial, error) {
	defer rows.Close()

	var result []PerSocial
	for rows.Next() {
		var row PerSocial
		if err := rows.Scan(&row.Provider, &row.Count); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
