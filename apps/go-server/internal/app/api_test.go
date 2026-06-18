package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/authcompat"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/posts"
)

func TestNewAPIHandlerWiresAuthRoutesToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Organization"`)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	handler := NewAPIHandler(config.Config{
		JWTSecret:           "postiz-secret",
		DisableRegistration: true,
	}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/auth/can-register", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}

	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["register"] {
		t.Fatal("expected register=false from Postgres-backed organization count")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresPublicV1APIKeyAuthToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE o."apiKey" = $1 LIMIT 1`)).
		WithArgs("api_key").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api_key", false, true, "TEAM", 30, false))

	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/public/v1/is-connected", nil)
	request.Header.Set("Authorization", "api_key")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]bool
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body["connected"] {
		t.Fatalf("expected connected=true, got %#v", body)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresUserSelfRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/user/self", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}

	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["orgId"] != "org_1" || body["role"] != "ADMIN" {
		t.Fatalf("unexpected /user/self body: %#v", body)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresUserPersonalRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT u.id, u.name, u.bio, m.id, m.path FROM "User" u LEFT JOIN "Media" m ON m.id = u."pictureId" WHERE u.id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "bio", "mediaId", "path"}).
			AddRow("user_1", "Ada", "Computing pioneer", nil, nil))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/user/personal", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["name"] != "Ada" || body["bio"] != "Computing pioneer" {
		t.Fatalf("unexpected personal body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresRotateAPIKeyRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "Organization" SET "apiKey" = $1, "updatedAt" = NOW() WHERE id = $2`)).
		WithArgs(sqlmock.AnyArg(), "org_1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodPost, "/user/api-key/rotate", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]string
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["apiKey"] == "" {
		t.Fatalf("expected rotated api key, got %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresWebhookListRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT w.id, w.name, w."organizationId", w.url, w."deletedAt", w."createdAt", w."updatedAt", i.id, i.picture, i.name FROM "Webhooks" w LEFT JOIN "IntegrationsWebhooks" iw ON iw."webhookId" = w.id LEFT JOIN "Integration" i ON i.id = iw."integrationId" WHERE w."organizationId" = $1 AND w."deletedAt" IS NULL`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "organizationId", "url", "deletedAt", "createdAt", "updatedAt", "integrationId", "picture", "integrationName"}).
			AddRow("webhook_1", "Publish webhook", "org_1", "https://hooks.example.com/postiz", nil, now, now, nil, nil, nil))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/webhooks", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body []map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0]["id"] != "webhook_1" {
		t.Fatalf("unexpected webhooks body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresOAuthAppRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM "OAuthApp" app LEFT JOIN "Media" m ON m.id = app."pictureId" WHERE app."organizationId" = $1 AND app."deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "name", "description", "pictureId", "redirectUrl", "clientId", "clientSecret", "createdAt", "updatedAt", "deletedAt", "mediaId", "path"}).
			AddRow("oauth_app_1", "org_1", "My App", nil, nil, "https://example.com/callback", "pca_client", "encrypted", now, now, nil, nil, nil))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/user/oauth-app", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["id"] != "oauth_app_1" || body["clientId"] != "pca_client" {
		t.Fatalf("unexpected oauth app body: %#v", body)
	}
	if _, ok := body["clientSecret"]; ok {
		t.Fatalf("oauth app read leaked clientSecret: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresPublicOAuthAuthorizeRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT app.id, app."organizationId", app.name, app.description, app."pictureId", app."redirectUrl", app."clientId", app."clientSecret", app."createdAt", app."updatedAt", app."deletedAt", m.id, m.path FROM "OAuthApp" app LEFT JOIN "Media" m ON m.id = app."pictureId" WHERE app."clientId" = $1 AND app."deletedAt" IS NULL LIMIT 1`)).
		WithArgs("pca_client").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "name", "description", "pictureId", "redirectUrl", "clientId", "clientSecret", "createdAt", "updatedAt", "deletedAt", "mediaId", "path"}).
			AddRow("oauth_app_1", "org_1", "Client App", nil, nil, "https://client.local/callback", "pca_client", "encrypted", now, now, nil, nil, nil))

	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/oauth/authorize?client_id=pca_client&response_type=code&state=state_1", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	app, ok := body["app"].(map[string]any)
	if !ok || app["clientId"] != "pca_client" || body["state"] != "state_1" {
		t.Fatalf("unexpected oauth authorize body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresTeamRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT uo.role, u.id, u.email, u."sendSuccessEmails", u."sendFailureEmails", u."sendStreakEmails" FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = $1 ORDER BY uo."createdAt" ASC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"role", "id", "email", "sendSuccessEmails", "sendFailureEmails", "sendStreakEmails"}).
			AddRow("ADMIN", "user_1", "user@example.com", true, true, true))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret", FrontendURL: "https://frontend.local"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/settings/team", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	users, ok := body["users"].([]any)
	if !ok || len(users) != 1 {
		t.Fatalf("unexpected team body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresAnalyticsRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "internalId", "organizationId", "providerIdentifier", type, token FROM "Integration" WHERE "organizationId" = $1 AND id = $2 AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1", "integration_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "internalId", "organizationId", "providerIdentifier", "type", "token"}).
			AddRow("integration_1", "mock-account", "org_1", "mock", "social", "token"))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/analytics/integration_1?date=7", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body []any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 0 {
		t.Fatalf("expected empty analytics fallback, got %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresAnnouncementsRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, true, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, title, description, color, "createdAt" FROM "Announcement" ORDER BY "createdAt" DESC`)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "description", "color", "createdAt"}).
			AddRow("announcement_1", "Update", "Details", "INFO", now))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/announcements", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body []map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0]["id"] != "announcement_1" {
		t.Fatalf("unexpected announcements body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresIntegrationListRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT i.id, i."internalId", i."organizationId", i.name, COALESCE(i.picture, ''), i."providerIdentifier", i.type, i.token, i.disabled, COALESCE(i."refreshToken", ''), COALESCE(i.profile, ''), i."inBetweenSteps", i."refreshNeeded", i."postingTimes", COALESCE(i."additionalSettings", '[]'), COALESCE(c.id, ''), COALESCE(c.name, '') FROM "Integration" i LEFT JOIN "Customer" c ON c.id = i."customerId" AND c."deletedAt" IS NULL WHERE i."organizationId" = $1 AND i."deletedAt" IS NULL ORDER BY i."createdAt" DESC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "internalId", "organizationId", "name", "picture", "providerIdentifier", "type", "token", "disabled", "refreshToken", "profile", "inBetweenSteps", "refreshNeeded", "postingTimes", "additionalSettings", "customerId", "customerName",
		}).AddRow("integration_1", "mock-account", "org_1", "Mock Channel", "", "mock", "social", "mock-token", false, "", "mock.profile", false, false, `[{"time":120}]`, "[]", "", ""))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/integrations/list", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}

	var body map[string][]map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body["integrations"]) != 1 {
		t.Fatalf("expected one integration, got %#v", body)
	}
	if body["integrations"][0]["identifier"] != "mock" {
		t.Fatalf("unexpected integration body: %#v", body["integrations"][0])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresPostListRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT p.id, p.content, p."publishDate", p."releaseURL", p."releaseId", p.state, p."intervalInDays", p."group", p."creationMethod", i.id, i."providerIdentifier", i.name, COALESCE(i.picture, '') FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL AND p."intervalInDays" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 AND p.state IN ('QUEUE', 'DRAFT', 'PUBLISHED', 'ERROR') AND p."publishDate" >= $2 ORDER BY p."publishDate" ASC LIMIT $3 OFFSET $4`)).
		WithArgs("org_1", sqlmock.AnyArg(), 100, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "content", "publishDate", "releaseURL", "releaseId", "state", "intervalInDays", "group", "creationMethod", "integrationId", "providerIdentifier", "integrationName", "picture",
		}).AddRow("post_1", "Scheduled content", time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC), nil, nil, "QUEUE", nil, "group_1", "WEB", "integration_1", "mock", "Mock Channel", ""))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Post" p JOIN "Integration" i ON i.id = p."integrationId" WHERE p."organizationId" = $1 AND p."deletedAt" IS NULL AND p."parentPostId" IS NULL AND p."intervalInDays" IS NULL AND i."deletedAt" IS NULL AND i."organizationId" = $1 AND p.state IN ('QUEUE', 'DRAFT', 'PUBLISHED', 'ERROR') AND p."publishDate" >= $2`)).
		WithArgs("org_1", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/posts/list?page=0&limit=100&state=all", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}

	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	postsList, ok := body["p"].([]any)
	if !ok || len(postsList) != 1 {
		t.Fatalf("expected minified posts list, got %#v", body)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresShortlinkRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT shortlink FROM "Organization" WHERE id = $1 LIMIT 1`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"shortlink"}).AddRow("ASK"))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/settings/shortlink", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]string
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["shortlink"] != "ASK" {
		t.Fatalf("expected ASK shortlink preference, got %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresNotificationCountRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	lastRead := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT "lastReadNotifications" FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{"lastReadNotifications"}).AddRow(lastRead))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM "Notifications" WHERE "organizationId" = $1 AND "createdAt" > $2`)).
		WithArgs("org_1", lastRead).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/notifications", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]int
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["total"] != 2 {
		t.Fatalf("unexpected notification body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresSetListRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", name, content, "createdAt", "updatedAt" FROM "Sets" WHERE "organizationId" = $1 ORDER BY "createdAt" DESC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "name", "content", "createdAt", "updatedAt"}).
			AddRow("set_1", "org_1", "Launch set", "[]", time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC), time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/sets", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body []map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0]["id"] != "set_1" {
		t.Fatalf("unexpected sets body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresSignatureDefaultRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", content, "autoAdd", "createdAt", "updatedAt", "deletedAt" FROM "Signatures" WHERE "organizationId" = $1 AND "autoAdd" = true AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "content", "autoAdd", "createdAt", "updatedAt", "deletedAt"}))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/signatures/default", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 0 {
		t.Fatalf("expected empty signature object, got %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresUserSubscriptionRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "PRO", 30, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", "subscriptionTier"::text, identifier, "cancelAt", period::text, "totalChannels", "isLifetime", "createdAt", "updatedAt", "deletedAt" FROM "Subscription" WHERE "organizationId" = $1 AND "deletedAt" IS NULL LIMIT 1`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "subscriptionTier", "identifier", "cancelAt", "period", "totalChannels", "isLifetime", "createdAt", "updatedAt", "deletedAt"}).
			AddRow("sub_1", "org_1", "PRO", "stripe_sub_1", nil, "MONTHLY", 30, false, now, now, nil))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/user/subscription", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	subscription, ok := body["subscription"].(map[string]any)
	if !ok || subscription["subscriptionTier"] != "PRO" || subscription["period"] != "MONTHLY" {
		t.Fatalf("unexpected subscription body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresAutopostRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", title, content, "onSlot", "syncLast", url, "lastUrl", active, "addPicture", "generateContent", integrations, "deletedAt", "createdAt", "updatedAt" FROM "AutoPost" WHERE "organizationId" = $1 AND "deletedAt" IS NULL ORDER BY "createdAt" DESC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "title", "content", "onSlot", "syncLast", "url", "lastUrl", "active", "addPicture", "generateContent", "integrations", "deletedAt", "createdAt", "updatedAt"}).
			AddRow("autopost_1", "org_1", "RSS", "Content", true, false, "https://example.com/feed.xml", "https://example.com/new", true, false, true, `[{"id":"integration_1"}]`, nil, now, now))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/autopost", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body []map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0]["id"] != "autopost_1" || body[0]["integrations"] != `[{"id":"integration_1"}]` {
		t.Fatalf("unexpected autopost body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresAdminPlatformsRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, true, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT DISTINCT platform FROM "Errors" ORDER BY platform ASC`)).
		WillReturnRows(sqlmock.NewRows([]string{"platform"}).AddRow("mock"))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/admin/errors/platforms", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body []string
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0] != "mock" {
		t.Fatalf("unexpected platforms body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWiresThirdPartyRouteToPostgresStore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, identifier FROM "ThirdParty" WHERE "organizationId" = $1 AND "deletedAt" IS NULL ORDER BY "createdAt" DESC`)).
		WithArgs("org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "identifier"}).AddRow("third_1", "HeyGen", "heygen"))

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	handler := NewAPIHandler(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db)

	request := httptest.NewRequest(http.MethodGet, "/third-party", nil)
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	var body []map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0]["identifier"] != "heygen" || body[0]["title"] != "HeyGen" {
		t.Fatalf("unexpected third-party body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestNewAPIHandlerWithWorkflowStarterSubmitsPostForComplianceReview(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, email, COALESCE(password, ''), "providerName", activated, "isSuperAdmin", COALESCE(name, ''), COALESCE("lastName", ''), timezone FROM "User" WHERE id = $1 LIMIT 1`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "email", "password", "providerName", "activated", "isSuperAdmin", "name", "lastName", "timezone",
		}).AddRow("user_1", "user@example.com", "", "LOCAL", true, false, "Ada", "", 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT o.id, o.name, COALESCE(o."apiKey", ''), o."isTrailing", o."allowTrial", uo.role, uo.disabled, uo."userId", COALESCE(s."subscriptionTier"::text, ''), COALESCE(s."totalChannels", 0), COALESCE(s."isLifetime", false) FROM "Organization" o JOIN "UserOrganization" uo ON uo."organizationId" = o.id LEFT JOIN "Subscription" s ON s."organizationId" = o.id WHERE uo."userId" = $1 ORDER BY o."createdAt" ASC`)).
		WithArgs("user_1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "apiKey", "isTrailing", "allowTrial", "role", "disabled", "userId", "subscriptionTier", "totalChannels", "isLifetime",
		}).AddRow("org_1", "Acme", "api-key", false, true, "ADMIN", false, "user_1", "", 0, false))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, "organizationId", "providerIdentifier", name, COALESCE(picture, '') FROM "Integration" WHERE id = $1 AND "organizationId" = $2 AND "deletedAt" IS NULL AND disabled = false LIMIT 1`)).
		WithArgs("integration_1", "org_1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "providerIdentifier", "name", "picture"}).
			AddRow("integration_1", "org_1", "mock", "Mock Channel", ""))
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "Post" (id, state, "publishDate", "organizationId", "integrationId", content, delay, "group", "parentPostId", settings, image, "creationMethod", "intervalInDays", "approvedSubmitForOrder", "createdAt", "updatedAt") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10, $11, $12, $13, 'NO', NOW(), NOW()) ON CONFLICT (id) DO UPDATE SET state = EXCLUDED.state, "publishDate" = EXCLUDED."publishDate", "integrationId" = EXCLUDED."integrationId", content = EXCLUDED.content, delay = EXCLUDED.delay, "group" = EXCLUDED."group", "parentPostId" = EXCLUDED."parentPostId", settings = EXCLUDED.settings, image = EXCLUDED.image, "creationMethod" = EXCLUDED."creationMethod", "intervalInDays" = EXCLUDED."intervalInDays", "lastMessageId" = NULL, "submittedForOrderId" = NULL, "updatedAt" = NOW() RETURNING id`)).
		WithArgs(sqlmock.AnyArg(), "DRAFT", sqlmock.AnyArg(), "org_1", "integration_1", "Hello", 0, sqlmock.AnyArg(), "", `{"__type":"mock"}`, "[]", "WEB", nil).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("post_1"))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT u.id, u.email, uo.role FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = $1 AND uo.disabled = false AND uo.role IN ($2) AND u."activated" = true ORDER BY uo."createdAt" ASC`)).
		WithArgs("org_1", "COMPLIANCE").
		WillReturnRows(sqlmock.NewRows([]string{"id", "email", "role"}))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT u.id, u.email, uo.role FROM "UserOrganization" uo JOIN "User" u ON u.id = uo."userId" WHERE uo."organizationId" = $1 AND uo.disabled = false AND uo.role IN ($2, $3) AND u."activated" = true ORDER BY uo."createdAt" ASC`)).
		WithArgs("org_1", "ADMIN", "SUPERADMIN").
		WillReturnRows(sqlmock.NewRows([]string{"id", "email", "role"}).
			AddRow("user_1", "user@example.com", "ADMIN"))
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO "PostReview" (id, "organizationId", "submitterUserId", status, "requestedPublishDate", snapshot, "policySnapshot", "createdAt", "updatedAt") VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, NULLIF($7, ''), NOW(), NOW()) RETURNING id, "organizationId", COALESCE("submitterUserId", ''), status, "requestedPublishDate", COALESCE(snapshot, ''), COALESCE("policySnapshot", ''), "createdAt", "updatedAt"`)).
		WithArgs(sqlmock.AnyArg(), "org_1", "user_1", "PENDING", sqlmock.AnyArg(), sqlmock.AnyArg(), `{"status":"manual_review_required"}`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "organizationId", "submitterUserId", "status", "requestedPublishDate", "snapshot", "policySnapshot", "createdAt", "updatedAt"}).
			AddRow("review_1", "org_1", "user_1", "PENDING", time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC), "{}", `{"status":"manual_review_required"}`, time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC), time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "PostReviewPost" (id, "reviewId", "postId", "integrationId", "integrationName", "providerIdentifier", "group", content, "createdAt") VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6, NULLIF($7, ''), NULLIF($8, ''), NOW())`)).
		WithArgs(sqlmock.AnyArg(), "review_1", "post_1", "integration_1", "Mock Channel", "mock", sqlmock.AnyArg(), "Hello").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "PostReviewEvent" (id, "reviewId", "organizationId", "actorUserId", type, payload, "createdAt") VALUES ($1, $2, $3, NULLIF($4, ''), 'SUBMITTED', $5, NOW())`)).
		WithArgs(sqlmock.AnyArg(), "review_1", "org_1", "user_1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "PostReviewEmail" (id, "reviewId", "organizationId", "recipientUserId", "recipientEmail", subject, html, status, attempts, "createdAt", "updatedAt") VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, 'QUEUED', 0, NOW(), NOW())`)).
		WithArgs(sqlmock.AnyArg(), "review_1", "org_1", "user_1", "user@example.com", "Gomposter compliance review required", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "PostReviewEvent" (id, "reviewId", "organizationId", type, payload, "createdAt") VALUES ($1, $2, $3, 'EMAIL_QUEUED', $4, NOW())`)).
		WithArgs(sqlmock.AnyArg(), "review_1", "org_1", `{"recipients":1}`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	token, err := authcompat.SignJWT(map[string]any{"id": "user_1"}, "postiz-secret")
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	starter := &appWorkflowStarter{}
	handler := NewAPIHandlerWithWorkflowStarter(config.Config{JWTSecret: "postiz-secret"}, slog.Default(), db, starter)
	requestBody := `{"type":"schedule","date":"2026-06-17T10:00:00","shortLink":false,"tags":[],"posts":[{"integration":{"id":"integration_1"},"settings":{},"value":[{"content":"Hello","image":[]}]}]}`

	request := httptest.NewRequest(http.MethodPost, "/posts", strings.NewReader(requestBody))
	request.Header.Set("auth", token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if len(starter.started) != 0 {
		t.Fatalf("expected no workflow start before approval, got %#v", starter.started)
	}
	var body []posts.CreatePostResult
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body) != 1 || body[0].ReviewID != "review_1" || body[0].ReviewStatus != "PENDING" {
		t.Fatalf("unexpected create body: %#v", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

type appWorkflowStarter struct {
	started []posts.StartPostWorkflowRequest
}

func (s *appWorkflowStarter) StartPostWorkflow(_ context.Context, req posts.StartPostWorkflowRequest) error {
	s.started = append(s.started, req)
	return nil
}
