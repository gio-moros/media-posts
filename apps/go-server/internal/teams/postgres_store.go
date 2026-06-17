package teams

import (
	"context"
	"database/sql"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) List(ctx context.Context, orgID string) (TeamResponse, error) {
	const query = `SELECT uo.role, u.id, u.email, u."sendSuccessEmails", u."sendFailureEmails", u."sendStreakEmails" FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = $1 ORDER BY uo."createdAt" ASC`

	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return TeamResponse{}, err
	}
	defer rows.Close()

	var response TeamResponse
	for rows.Next() {
		var member Member
		if err := rows.Scan(
			&member.Role,
			&member.User.ID,
			&member.User.Email,
			&member.User.SendSuccessEmails,
			&member.User.SendFailureEmails,
			&member.User.SendStreakEmails,
		); err != nil {
			return TeamResponse{}, err
		}
		response.Users = append(response.Users, member)
	}
	if err := rows.Err(); err != nil {
		return TeamResponse{}, err
	}
	if response.Users == nil {
		response.Users = []Member{}
	}
	return response, nil
}

func (s *PostgresStore) Membership(ctx context.Context, orgID string, userID string) (*UserOrganization, error) {
	const query = `SELECT id, "userId", "organizationId", disabled, role, "createdAt", "updatedAt" FROM "UserOrganization" WHERE "organizationId" = $1 AND "userId" = $2 LIMIT 1`

	membership, err := scanUserOrganization(s.db.QueryRowContext(ctx, query, orgID, userID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &membership, nil
}

func (s *PostgresStore) DeleteMember(ctx context.Context, orgID string, userID string) (UserOrganization, error) {
	const query = `DELETE FROM "UserOrganization" WHERE "userId" = $1 AND "organizationId" = $2 RETURNING id, "userId", "organizationId", disabled, role, "createdAt", "updatedAt"`

	return scanUserOrganization(s.db.QueryRowContext(ctx, query, userID, orgID))
}

type userOrganizationScanner interface {
	Scan(dest ...any) error
}

func scanUserOrganization(scanner userOrganizationScanner) (UserOrganization, error) {
	var row UserOrganization
	if err := scanner.Scan(&row.ID, &row.UserID, &row.OrganizationID, &row.Disabled, &row.Role, &row.CreatedAt, &row.UpdatedAt); err != nil {
		return UserOrganization{}, err
	}
	return row, nil
}
