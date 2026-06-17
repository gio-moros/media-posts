package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/media"
)

func TestMediaListUsesAuthContextAndQuery(t *testing.T) {
	const secret = "postiz-secret"
	store := &mediaRouteStore{
		listResult: media.ListResponse{
			Pages:   1,
			Results: []media.Media{{ID: "media_1", Name: "media.png", Path: "/uploads/media.png"}},
		},
	}
	handler := mediaRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), media.NewService(store, t.TempDir(), "", ""))

	request := httptest.NewRequest(http.MethodGet, "/media?page=2&search=logo", nil)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.listOrgID != "org_1" || store.listPage != 2 || store.listSearch != "logo" {
		t.Fatalf("unexpected list request: %#v", store)
	}
	var body media.ListResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Results) != 1 || body.Results[0].ID != "media_1" {
		t.Fatalf("unexpected list body: %#v", body)
	}
}

func TestMediaSaveMediaUsesBucketPath(t *testing.T) {
	const secret = "postiz-secret"
	store := &mediaRouteStore{}
	handler := mediaRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), media.NewService(store, t.TempDir(), "http://frontend.local", "https://bucket.local"))
	body := bytes.NewBufferString(`{"name":"media.png","originalName":"Original.png"}`)

	request := httptest.NewRequest(http.MethodPost, "/media/save-media", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.savedOrgID != "org_1" || store.savedName != "media.png" || store.savedPath != "https://bucket.local/media.png" {
		t.Fatalf("unexpected save request: %#v", store)
	}
}

func TestMediaUploadServerSavesMultipartFile(t *testing.T) {
	const secret = "postiz-secret"
	store := &mediaRouteStore{}
	handler := mediaRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), media.NewService(store, t.TempDir(), "http://frontend.local", ""))
	body, contentType := mediaMultipartBody(t, "file", "photo.png", tinyRoutePNG(), nil)

	request := httptest.NewRequest(http.MethodPost, "/media/upload-server", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.savedOrgID != "org_1" || store.savedOriginalName != "photo.png" || !strings.HasPrefix(store.savedPath, "http://frontend.local/uploads/") {
		t.Fatalf("unexpected upload save request: %#v", store)
	}
	var bodyMedia media.Media
	if err := json.NewDecoder(response.Body).Decode(&bodyMedia); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if bodyMedia.ID != "media_1" {
		t.Fatalf("unexpected upload body: %#v", bodyMedia)
	}
}

func TestMediaUploadSimplePreventSaveReturnsPathOnly(t *testing.T) {
	const secret = "postiz-secret"
	store := &mediaRouteStore{}
	handler := mediaRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), media.NewService(store, t.TempDir(), "", ""))
	body, contentType := mediaMultipartBody(t, "file", "photo.png", tinyRoutePNG(), map[string]string{"preventSave": "true"})

	request := httptest.NewRequest(http.MethodPost, "/media/upload-simple", body)
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusOK, response.Code, response.Body.String())
	}
	if store.savedName != "" {
		t.Fatalf("expected preventSave not to persist media: %#v", store)
	}
	var bodyMap map[string]string
	if err := json.NewDecoder(response.Body).Decode(&bodyMap); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !strings.HasPrefix(bodyMap["path"], "/uploads/") {
		t.Fatalf("unexpected preventSave body: %#v", bodyMap)
	}
}

func TestMediaInformationAndDeleteUseAuthContext(t *testing.T) {
	const secret = "postiz-secret"
	store := &mediaRouteStore{}
	handler := mediaRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), media.NewService(store, t.TempDir(), "", ""))
	token := mustRouteJWT(t, secret, "user_1")

	info := httptest.NewRequest(http.MethodPost, "/media/information", bytes.NewBufferString(`{"id":"media_1","alt":"Alt","thumbnail":"/uploads/thumb.png","thumbnailTimestamp":4}`))
	info.Header.Set("auth", token)
	infoResponse := httptest.NewRecorder()
	handler.ServeHTTP(infoResponse, info)
	if infoResponse.Code != http.StatusOK {
		t.Fatalf("expected information status %d, got %d with body %q", http.StatusOK, infoResponse.Code, infoResponse.Body.String())
	}
	if store.infoOrgID != "org_1" || store.infoRequest.ID != "media_1" || store.infoRequest.ThumbnailTimestamp == nil || *store.infoRequest.ThumbnailTimestamp != 4 {
		t.Fatalf("unexpected information request: %#v", store)
	}

	deleted := httptest.NewRequest(http.MethodDelete, "/media/media_1", nil)
	deleted.Header.Set("auth", token)
	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, deleted)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("expected delete status %d, got %d with body %q", http.StatusOK, deleteResponse.Code, deleteResponse.Body.String())
	}
	if store.deleteOrgID != "org_1" || store.deleteID != "media_1" {
		t.Fatalf("unexpected delete request: %#v", store)
	}
}

func TestMediaGenerateImageRoutesReturnDataURLAndSavedMedia(t *testing.T) {
	const secret = "postiz-secret"
	store := &mediaRouteStore{}
	handler := mediaRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), media.NewService(store, t.TempDir(), "http://frontend.local", ""))
	token := mustRouteJWT(t, secret, "user_1")

	generate := httptest.NewRequest(http.MethodPost, "/media/generate-image", strings.NewReader(`{"prompt":"launch image"}`))
	generate.Header.Set("auth", token)
	generateResponse := httptest.NewRecorder()
	handler.ServeHTTP(generateResponse, generate)
	if generateResponse.Code != http.StatusOK {
		t.Fatalf("generate image: expected status %d, got %d with body %q", http.StatusOK, generateResponse.Code, generateResponse.Body.String())
	}
	var generated media.GenerateImageResponse
	if err := json.NewDecoder(generateResponse.Body).Decode(&generated); err != nil {
		t.Fatalf("generate image decode: %v", err)
	}
	if !strings.HasPrefix(generated.Output, "data:image/png;base64,") {
		t.Fatalf("expected data URL image output, got %#v", generated)
	}

	withPrompt := httptest.NewRequest(http.MethodPost, "/media/generate-image-with-prompt", strings.NewReader(`{"prompt":"launch image"}`))
	withPrompt.Header.Set("auth", token)
	withPromptResponse := httptest.NewRecorder()
	handler.ServeHTTP(withPromptResponse, withPrompt)
	if withPromptResponse.Code != http.StatusOK {
		t.Fatalf("generate image with prompt: expected status %d, got %d with body %q", http.StatusOK, withPromptResponse.Code, withPromptResponse.Body.String())
	}
	var saved media.Media
	if err := json.NewDecoder(withPromptResponse.Body).Decode(&saved); err != nil {
		t.Fatalf("generate image with prompt decode: %v", err)
	}
	if saved.ID != "media_1" || store.savedOrgID != "org_1" || !strings.HasSuffix(store.savedName, ".png") || !strings.HasPrefix(store.savedPath, "http://frontend.local/uploads/") {
		t.Fatalf("unexpected generated media saved=%#v store=%#v", saved, store)
	}
}

func TestMediaMultipartRoutesUseClientAndSaveOnComplete(t *testing.T) {
	const secret = "postiz-secret"
	store := &mediaRouteStore{}
	service := media.NewService(store, t.TempDir(), "http://frontend.local", "https://bucket.local")
	service.SetMultipartClient(&mediaRouteMultipartClient{})
	handler := mediaRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), service)
	token := mustRouteJWT(t, secret, "user_1")

	create := httptest.NewRequest(http.MethodPost, "/media/create-multipart-upload", strings.NewReader(`{"file":{"name":"video.mp4"},"fileHash":"hash_1"}`))
	create.Header.Set("auth", token)
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, create)
	if createResponse.Code != http.StatusOK {
		t.Fatalf("create: expected status %d, got %d with body %q", http.StatusOK, createResponse.Code, createResponse.Body.String())
	}
	var createBody media.CreateMultipartUploadResponse
	if err := json.NewDecoder(createResponse.Body).Decode(&createBody); err != nil {
		t.Fatalf("create decode: %v", err)
	}
	if createBody.UploadID != "upload_1" || !strings.HasSuffix(createBody.Key, ".mp4") {
		t.Fatalf("unexpected create body: %#v", createBody)
	}

	sign := httptest.NewRequest(http.MethodPost, "/media/sign-part", strings.NewReader(`{"key":"`+createBody.Key+`","uploadId":"upload_1","partNumber":1}`))
	sign.Header.Set("auth", token)
	signResponse := httptest.NewRecorder()
	handler.ServeHTTP(signResponse, sign)
	if signResponse.Code != http.StatusOK {
		t.Fatalf("sign: expected status %d, got %d with body %q", http.StatusOK, signResponse.Code, signResponse.Body.String())
	}
	var signBody media.SignPartResponse
	if err := json.NewDecoder(signResponse.Body).Decode(&signBody); err != nil {
		t.Fatalf("sign decode: %v", err)
	}
	if signBody.URL == "" {
		t.Fatalf("expected signed URL, got %#v", signBody)
	}

	complete := httptest.NewRequest(http.MethodPost, "/media/complete-multipart-upload", strings.NewReader(`{"key":"`+createBody.Key+`","uploadId":"upload_1","file":{"name":"video.mp4"},"parts":[{"ETag":"etag_1","PartNumber":1}]}`))
	complete.Header.Set("auth", token)
	completeResponse := httptest.NewRecorder()
	handler.ServeHTTP(completeResponse, complete)
	if completeResponse.Code != http.StatusOK {
		t.Fatalf("complete: expected status %d, got %d with body %q", http.StatusOK, completeResponse.Code, completeResponse.Body.String())
	}
	var completeBody media.CompleteMultipartUploadResponse
	if err := json.NewDecoder(completeResponse.Body).Decode(&completeBody); err != nil {
		t.Fatalf("complete decode: %v", err)
	}
	if completeBody.Location == "" || completeBody.Saved.ID != "media_1" || store.savedOrgID != "org_1" {
		t.Fatalf("unexpected complete body=%#v store=%#v", completeBody, store)
	}
}

func TestMediaMultipartReturnsNotImplementedWhenUnconfigured(t *testing.T) {
	const secret = "postiz-secret"
	handler := mediaRoutesTestHandler(config.Config{JWTSecret: secret}, integrationRouteResolver(secret), media.NewService(&mediaRouteStore{}, t.TempDir(), "", ""))

	request := httptest.NewRequest(http.MethodPost, "/media/create-multipart-upload", strings.NewReader(`{"file":{"name":"video.mp4"}}`))
	request.Header.Set("auth", mustRouteJWT(t, secret, "user_1"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotImplemented {
		t.Fatalf("expected status %d, got %d with body %q", http.StatusNotImplemented, response.Code, response.Body.String())
	}
}

func mediaRoutesTestHandler(cfg config.Config, resolver *account.ContextResolver, service *media.Service) http.Handler {
	mux := http.NewServeMux()
	RegisterMediaRoutes(mux, cfg, resolver, service)
	return withCommonHeaders(WithPostizCORS(cfg, mux))
}

func mediaMultipartBody(t *testing.T, field string, name string, content []byte, fields map[string]string) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	part, err := writer.CreateFormFile(field, name)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	return body, writer.FormDataContentType()
}

func tinyRoutePNG() []byte {
	return []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
		0x42, 0x60, 0x82,
	}
}

type mediaRouteStore struct {
	savedOrgID        string
	savedName         string
	savedPath         string
	savedOriginalName string
	listOrgID         string
	listPage          int
	listSearch        string
	listResult        media.ListResponse
	infoOrgID         string
	infoRequest       media.SaveInformationRequest
	deleteOrgID       string
	deleteID          string
}

type mediaRouteMultipartClient struct{}

func (s *mediaRouteStore) SaveFile(_ context.Context, orgID string, name string, path string, originalName string) (media.Media, error) {
	s.savedOrgID = orgID
	s.savedName = name
	s.savedPath = path
	s.savedOriginalName = originalName
	original := originalName
	return media.Media{ID: "media_1", Name: name, OriginalName: &original, Path: path}, nil
}

func (s *mediaRouteStore) List(_ context.Context, orgID string, page int, search string) (media.ListResponse, error) {
	s.listOrgID = orgID
	s.listPage = page
	s.listSearch = search
	return s.listResult, nil
}

func (s *mediaRouteStore) SaveInformation(_ context.Context, orgID string, req media.SaveInformationRequest) (media.Media, error) {
	s.infoOrgID = orgID
	s.infoRequest = req
	alt := req.Alt
	return media.Media{ID: req.ID, Name: "media.png", Path: "/uploads/media.png", Alt: &alt, ThumbnailTimestamp: req.ThumbnailTimestamp}, nil
}

func (s *mediaRouteStore) Delete(_ context.Context, orgID string, id string) (media.Media, error) {
	s.deleteOrgID = orgID
	s.deleteID = id
	return media.Media{ID: id, Name: "media.png", Path: "/uploads/media.png"}, nil
}

func (m *mediaRouteMultipartClient) CreateMultipartUpload(_ context.Context, key string, _ string, _ string) (media.CreateMultipartUploadResponse, error) {
	return media.CreateMultipartUploadResponse{UploadID: "upload_1", Key: key}, nil
}

func (m *mediaRouteMultipartClient) PresignUploadPart(_ context.Context, key string, _ string, partNumber int) (string, error) {
	return "https://upload.local/" + key + "/" + strconv.Itoa(partNumber), nil
}

func (m *mediaRouteMultipartClient) ListParts(_ context.Context, _ string, _ string) ([]media.MultipartPart, error) {
	return []media.MultipartPart{{ETag: "etag_1", PartNumber: 1}}, nil
}

func (m *mediaRouteMultipartClient) CompleteMultipartUpload(_ context.Context, key string, _ string, _ []media.MultipartPart) (media.CompleteMultipartUploadResponse, error) {
	return media.CompleteMultipartUploadResponse{Location: "https://bucket.local/" + key, Key: key}, nil
}

func (m *mediaRouteMultipartClient) AbortMultipartUpload(_ context.Context, _ string, _ string) (map[string]any, error) {
	return map[string]any{}, nil
}
