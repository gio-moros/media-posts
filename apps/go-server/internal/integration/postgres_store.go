package integration

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

type PostgresStore struct {
	db          *sql.DB
	idGenerator func() string
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{
		db:          db,
		idGenerator: newID,
	}
}

func (s *PostgresStore) ListByOrganization(ctx context.Context, orgID string) ([]Integration, error) {
	const query = `SELECT i.id, i."internalId", i."organizationId", i.name, COALESCE(i.picture, ''), i."providerIdentifier", i.type, i.token, i.disabled, COALESCE(i."refreshToken", ''), COALESCE(i.profile, ''), i."inBetweenSteps", i."refreshNeeded", i."postingTimes", COALESCE(i."additionalSettings", '[]'), COALESCE(c.id, ''), COALESCE(c.name, '') FROM "Integration" i LEFT JOIN "Customer" c ON c.id = i."customerId" AND c."deletedAt" IS NULL WHERE i."organizationId" = $1 AND i."deletedAt" IS NULL ORDER BY i."createdAt" DESC`

	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var integrations []Integration
	for rows.Next() {
		integration, err := scanIntegration(rows)
		if err != nil {
			return nil, err
		}
		integrations = append(integrations, integration)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return integrations, nil
}

func (s *PostgresStore) IntegrationByID(ctx context.Context, orgID string, id string) (*Integration, error) {
	const query = `SELECT i.id, i."internalId", i."organizationId", i.name, COALESCE(i.picture, ''), i."providerIdentifier", i.type, i.token, i.disabled, COALESCE(i."refreshToken", ''), COALESCE(i.profile, ''), i."inBetweenSteps", i."refreshNeeded", i."postingTimes", COALESCE(i."additionalSettings", '[]'), COALESCE(c.id, ''), COALESCE(c.name, '') FROM "Integration" i LEFT JOIN "Customer" c ON c.id = i."customerId" AND c."deletedAt" IS NULL WHERE i."organizationId" = $1 AND i.id = $2 AND i."deletedAt" IS NULL LIMIT 1`

	row, err := scanIntegration(s.db.QueryRowContext(ctx, query, orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *PostgresStore) UpsertIntegration(ctx context.Context, req UpsertIntegration) (Integration, error) {
	const query = `INSERT INTO "Integration" (id, "internalId", "organizationId", name, picture, "providerIdentifier", type, token, disabled, "refreshToken", profile, "inBetweenSteps", "refreshNeeded", "postingTimes", "rootInternalId", "additionalSettings", "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, false, $9, $10, $11, false, $12, $2, $13, NOW(), NOW()) ON CONFLICT ("organizationId", "internalId") DO UPDATE SET type = EXCLUDED.type, name = EXCLUDED.name, picture = COALESCE(EXCLUDED.picture, "Integration".picture), "providerIdentifier" = EXCLUDED."providerIdentifier", token = EXCLUDED.token, "refreshToken" = EXCLUDED."refreshToken", profile = EXCLUDED.profile, "inBetweenSteps" = EXCLUDED."inBetweenSteps", "refreshNeeded" = false, "additionalSettings" = EXCLUDED."additionalSettings", "deletedAt" = NULL, "updatedAt" = NOW() RETURNING id, "internalId", "organizationId", name, COALESCE(picture, ''), "providerIdentifier", type, token, disabled, COALESCE("refreshToken", ''), COALESCE(profile, ''), "inBetweenSteps", "refreshNeeded", "postingTimes", COALESCE("additionalSettings", '[]'), '', ''`

	row := s.db.QueryRowContext(
		ctx,
		query,
		s.idGenerator(),
		req.InternalID,
		req.OrganizationID,
		req.Name,
		req.Picture,
		req.ProviderIdentifier,
		req.Type,
		req.Token,
		req.RefreshToken,
		req.Profile,
		req.InBetweenSteps,
		req.PostingTimes,
		req.AdditionalSettings,
	)

	return scanIntegration(row)
}

func (s *PostgresStore) IntegrationForOrder(ctx context.Context, id string, order string, userID string, orgID string) (*OrderIntegration, error) {
	const query = `SELECT i.id, i.name, COALESCE(i.picture, ''), i."inBetweenSteps", i."providerIdentifier" FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" JOIN "Orders" o ON o.id = p."submittedForOrderId" JOIN "MessagesGroup" mg ON mg.id = o."messageGroupId" WHERE p."integrationId" = $1 AND o.id = $2 AND (mg."sellerId" = $3 OR mg."buyerId" = $3 OR mg."buyerOrganizationId" = $4) LIMIT 1`

	var result OrderIntegration
	err := s.db.QueryRowContext(ctx, query, id, order, userID, orgID).Scan(
		&result.ID,
		&result.Name,
		&result.Picture,
		&result.InBetweenSteps,
		&result.ProviderIdentifier,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *PostgresStore) SaveProviderPage(ctx context.Context, orgID string, integrationID string, page ProviderPageInformation) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	targetID := integrationID
	var existingID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM "Integration" WHERE "organizationId" = $1 AND "internalId" = $2 LIMIT 1`, orgID, page.ID).Scan(&existingID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if existingID != "" && existingID != integrationID {
		if _, err := tx.ExecContext(ctx, `UPDATE "Post" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE "organizationId" = $1 AND "integrationId" = $2 AND "deletedAt" IS NULL`, orgID, integrationID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE "Integration" SET "internalId" = $3, "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2`, integrationID, orgID, "deleted_"+page.ID+"_"+s.idGenerator()); err != nil {
			return err
		}
		targetID = existingID
	}

	result, err := tx.ExecContext(
		ctx,
		`UPDATE "Integration" SET picture = NULLIF($3, ''), "internalId" = $4, name = $5, "inBetweenSteps" = false, token = $6, profile = $7, disabled = false, "deletedAt" = NULL, "updatedAt" = NOW() WHERE id = $1 AND "organizationId" = $2`,
		targetID,
		orgID,
		page.Picture,
		page.ID,
		page.Name,
		page.AccessToken,
		page.Username,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrIntegrationNotFound
	}

	return tx.Commit()
}

func (s *PostgresStore) ProviderIdentifier(ctx context.Context, orgID string, id string) (string, error) {
	const query = `SELECT "providerIdentifier" FROM "Integration" WHERE id = $2 AND "organizationId" = $1 AND "deletedAt" IS NULL LIMIT 1`
	var provider string
	err := s.db.QueryRowContext(ctx, query, orgID, id).Scan(&provider)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return provider, nil
}

func (s *PostgresStore) Mentions(ctx context.Context, platform string, query string) ([]Mention, error) {
	const sqlQuery = `SELECT name, username, image FROM "Mentions" WHERE platform = $1 AND (LOWER(name) LIKE '%' || LOWER($2) || '%' OR LOWER(username) LIKE '%' || LOWER($2) || '%') ORDER BY name ASC LIMIT 100`

	rows, err := s.db.QueryContext(ctx, sqlQuery, platform, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var mentions []Mention
	for rows.Next() {
		var row Mention
		if err := rows.Scan(&row.Name, &row.Username, &row.Image); err != nil {
			return nil, err
		}
		mentions = append(mentions, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return mentions, nil
}

func (s *PostgresStore) UpdateProviderSettings(ctx context.Context, orgID string, id string, settings string) error {
	const query = `UPDATE "Integration" SET "additionalSettings" = $3, "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1`
	_, err := s.db.ExecContext(ctx, query, orgID, id, settings)
	return err
}

func (s *PostgresStore) UpdateNameAndURL(ctx context.Context, orgID string, id string, req NameAndURLRequest) (UpdateResult, error) {
	const query = `UPDATE "Integration" SET name = COALESCE(NULLIF($3, ''), name), picture = COALESCE(NULLIF($4, ''), picture), "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1 RETURNING id`
	var result UpdateResult
	if err := s.db.QueryRowContext(ctx, query, orgID, id, req.Name, req.Picture).Scan(&result.ID); err != nil {
		return UpdateResult{}, err
	}
	return result, nil
}

func (s *PostgresStore) SetPostingTimes(ctx context.Context, orgID string, id string, times []PostingTime) (UpdateResult, error) {
	payload, err := json.Marshal(times)
	if err != nil {
		return UpdateResult{}, err
	}

	const query = `UPDATE "Integration" SET "postingTimes" = $3, "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1 RETURNING id`
	var result UpdateResult
	if err := s.db.QueryRowContext(ctx, query, orgID, id, string(payload)).Scan(&result.ID); err != nil {
		return UpdateResult{}, err
	}
	return result, nil
}

func (s *PostgresStore) SetDisabled(ctx context.Context, orgID string, id string, disabled bool) error {
	const query = `UPDATE "Integration" SET disabled = $3, "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1`
	_, err := s.db.ExecContext(ctx, query, orgID, id, disabled)
	return err
}

func (s *PostgresStore) DeleteChannel(ctx context.Context, orgID string, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	const deletePosts = `WITH affected_groups AS (SELECT DISTINCT "group" FROM "Post" WHERE "organizationId" = $1 AND "integrationId" = $2 AND "deletedAt" IS NULL) UPDATE "Post" p SET "deletedAt" = NOW(), "updatedAt" = NOW() FROM affected_groups g WHERE p."organizationId" = $1 AND p."group" = g."group"`
	if _, err := tx.ExecContext(ctx, deletePosts, orgID, id); err != nil {
		return err
	}

	const deleteIntegration = `UPDATE "Integration" SET "deletedAt" = NOW(), "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1`
	if _, err := tx.ExecContext(ctx, deleteIntegration, orgID, id); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *PostgresStore) PlugsByIntegration(ctx context.Context, orgID string, integrationID string) ([]Plug, error) {
	const query = `SELECT id, "organizationId", "plugFunction", data, "integrationId", activated FROM "Plugs" WHERE "organizationId" = $1 AND "integrationId" = $2`
	rows, err := s.db.QueryContext(ctx, query, orgID, integrationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var plugs []Plug
	for rows.Next() {
		var plug Plug
		if err := rows.Scan(&plug.ID, &plug.OrganizationID, &plug.PlugFunction, &plug.Data, &plug.IntegrationID, &plug.Activated); err != nil {
			return nil, err
		}
		plugs = append(plugs, plug)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return plugs, nil
}

func (s *PostgresStore) CreateOrUpdatePlug(ctx context.Context, orgID string, integrationID string, req PlugRequest) (PlugMutationResult, error) {
	fields, err := json.Marshal(req.Fields)
	if err != nil {
		return PlugMutationResult{}, err
	}

	const query = `INSERT INTO "Plugs" (id, "organizationId", "plugFunction", data, "integrationId", activated) VALUES ($1, $2, $3, $4, $5, true) ON CONFLICT ("plugFunction", "integrationId") DO UPDATE SET data = EXCLUDED.data RETURNING activated`
	var result PlugMutationResult
	if err := s.db.QueryRowContext(ctx, query, s.idGenerator(), orgID, req.Function, string(fields), integrationID).Scan(&result.Activated); err != nil {
		return PlugMutationResult{}, err
	}
	return result, nil
}

func (s *PostgresStore) SetPlugActivated(ctx context.Context, orgID string, plugID string, active bool) (PlugActivationResult, error) {
	const query = `UPDATE "Plugs" SET activated = $3 WHERE "organizationId" = $1 AND id = $2 RETURNING id`
	var result PlugActivationResult
	if err := s.db.QueryRowContext(ctx, query, orgID, plugID, active).Scan(&result.ID); err != nil {
		return PlugActivationResult{}, err
	}
	return result, nil
}

func (s *PostgresStore) Customers(ctx context.Context, orgID string) ([]Customer, error) {
	const query = `SELECT id, name, "orgId", "createdAt", "updatedAt", "deletedAt" FROM "Customer" WHERE "orgId" = $1 AND "deletedAt" IS NULL ORDER BY name ASC`
	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var customers []Customer
	for rows.Next() {
		customer, err := scanCustomer(rows)
		if err != nil {
			return nil, err
		}
		customers = append(customers, customer)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return customers, nil
}

func (s *PostgresStore) UpdateIntegrationGroup(ctx context.Context, orgID string, id string, group string) (UpdateResult, error) {
	const query = `UPDATE "Integration" SET "customerId" = NULLIF($3, ''), "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1 RETURNING id`
	var result UpdateResult
	if err := s.db.QueryRowContext(ctx, query, orgID, id, group).Scan(&result.ID); err != nil {
		return UpdateResult{}, err
	}
	return result, nil
}

func (s *PostgresStore) UpdateCustomerName(ctx context.Context, orgID string, id string, name string) (UpdateResult, error) {
	if name == "" {
		return s.UpdateIntegrationGroup(ctx, orgID, id, "")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return UpdateResult{}, err
	}
	defer tx.Rollback()

	customerID, err := customerIDByName(ctx, tx, orgID, name)
	if err != nil {
		return UpdateResult{}, err
	}
	if customerID == "" {
		customerID, err = createCustomer(ctx, tx, orgID, name)
		if err != nil {
			return UpdateResult{}, err
		}
	}

	var result UpdateResult
	const updateQuery = `UPDATE "Integration" SET "customerId" = $3, "updatedAt" = NOW() WHERE id = $2 AND "organizationId" = $1 RETURNING id`
	if err := tx.QueryRowContext(ctx, updateQuery, orgID, id, customerID).Scan(&result.ID); err != nil {
		return UpdateResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return UpdateResult{}, err
	}
	return result, nil
}

type integrationScanner interface {
	Scan(dest ...any) error
}

func scanIntegration(scanner integrationScanner) (Integration, error) {
	var integration Integration
	var customerID string
	var customerName string
	if err := scanner.Scan(
		&integration.ID,
		&integration.InternalID,
		&integration.OrganizationID,
		&integration.Name,
		&integration.Picture,
		&integration.ProviderIdentifier,
		&integration.Type,
		&integration.Token,
		&integration.Disabled,
		&integration.RefreshToken,
		&integration.Profile,
		&integration.InBetweenSteps,
		&integration.RefreshNeeded,
		&integration.PostingTimes,
		&integration.AdditionalSettings,
		&customerID,
		&customerName,
	); err != nil {
		return Integration{}, err
	}
	if customerID != "" {
		integration.Customer = &Customer{ID: customerID, Name: customerName}
	}
	return integration, nil
}

type customerScanner interface {
	Scan(dest ...any) error
}

func scanCustomer(scanner customerScanner) (Customer, error) {
	var customer Customer
	var deletedAt sql.NullTime
	if err := scanner.Scan(
		&customer.ID,
		&customer.Name,
		&customer.OrgID,
		&customer.CreatedAt,
		&customer.UpdatedAt,
		&deletedAt,
	); err != nil {
		return Customer{}, err
	}
	if deletedAt.Valid {
		customer.DeletedAt = &deletedAt.Time
	}
	return customer, nil
}

type txQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func customerIDByName(ctx context.Context, tx txQueryer, orgID string, name string) (string, error) {
	const query = `SELECT id FROM "Customer" WHERE "orgId" = $1 AND name = $2 AND "deletedAt" IS NULL LIMIT 1`
	var id string
	err := tx.QueryRowContext(ctx, query, orgID, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func createCustomer(ctx context.Context, tx txQueryer, orgID string, name string) (string, error) {
	const query = `INSERT INTO "Customer" (name, "orgId", "createdAt", "updatedAt") VALUES ($1, $2, NOW(), NOW()) RETURNING id`
	var id string
	if err := tx.QueryRowContext(ctx, query, name, orgID).Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

func newID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(fmt.Sprintf("generate integration id: %v", err))
	}

	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80

	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}
