package media

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"testing"
	"time"
)

func TestServiceSaveExternalUsesBucketBaseAndSanitizesName(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store, t.TempDir(), "http://frontend.local", "https://bucket.local")

	got, err := service.SaveExternal(context.Background(), "org_1", "../media.png", "Original.png")
	if err != nil {
		t.Fatalf("save external: %v", err)
	}

	if store.savedOrgID != "org_1" || store.savedName != "media.png" || store.savedPath != "https://bucket.local/media.png" {
		t.Fatalf("unexpected save call org=%q name=%q path=%q", store.savedOrgID, store.savedName, store.savedPath)
	}
	if got.ID != "media_1" {
		t.Fatalf("unexpected media row: %#v", got)
	}
}

func TestServiceUploadWritesLocalFileAndSavesRow(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store, t.TempDir(), "http://frontend.local", "")
	service.now = func() time.Time { return time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC) }
	service.idGen = func() string { return "abc123" }

	header := multipartHeader(t, "photo.png", tinyPNG())
	got, uploaded, err := service.Upload(context.Background(), "org_1", header, false)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	expectedPath := "http://frontend.local/uploads/2026/06/17/abc123.png"
	if uploaded.Path != expectedPath || uploaded.Name != "abc123.png" || uploaded.OriginalName != "photo.png" {
		t.Fatalf("unexpected uploaded file: %#v", uploaded)
	}
	if store.savedOrgID != "org_1" || store.savedName != "abc123.png" || store.savedPath != expectedPath || store.savedOriginalName != "photo.png" {
		t.Fatalf("unexpected save call: %#v", store)
	}
	if got.Path != expectedPath {
		t.Fatalf("unexpected saved media: %#v", got)
	}
}

func TestServiceUploadPreventSaveSkipsStore(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store, t.TempDir(), "", "")
	service.now = func() time.Time { return time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC) }
	service.idGen = func() string { return "abc123" }

	_, uploaded, err := service.Upload(context.Background(), "org_1", multipartHeader(t, "photo.png", tinyPNG()), true)
	if err != nil {
		t.Fatalf("upload prevent save: %v", err)
	}

	if uploaded.Path != "/uploads/2026/06/17/abc123.png" {
		t.Fatalf("unexpected uploaded path: %#v", uploaded)
	}
	if store.savedName != "" {
		t.Fatalf("expected store not to be called: %#v", store)
	}
}

func TestServiceUploadFromURLFetchesWritesAndSavesRow(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store, t.TempDir(), "http://frontend.local", "")
	service.now = func() time.Time { return time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC) }
	service.idGen = func() string { return "remote123" }
	service.urlFetcher = fakeURLFetcher{
		file: FetchedRemoteFile{
			OriginalName: "source",
			Content:      tinyPNG(),
		},
	}

	got, err := service.UploadFromURL(context.Background(), "org_1", "https://cdn.example/source")
	if err != nil {
		t.Fatalf("upload from url: %v", err)
	}

	expectedPath := "http://frontend.local/uploads/2026/06/17/remote123.png"
	if got.Path != expectedPath || store.savedName != "remote123.png" || store.savedOriginalName != "source.png" {
		t.Fatalf("unexpected upload from url result=%#v store=%#v", got, store)
	}
}

func TestParseRemoteURLRejectsLocalhost(t *testing.T) {
	if _, err := parseRemoteURL("https://127.0.0.1/photo.png"); !errors.Is(err, ErrInvalidMediaURL) {
		t.Fatalf("expected invalid media url for localhost, got %v", err)
	}
}

func multipartHeader(t *testing.T, name string, content []byte) *multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	request, err := http.NewRequest(http.MethodPost, "/media/upload-simple", &body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	if err := request.ParseMultipartForm(32 << 20); err != nil {
		t.Fatalf("parse multipart form: %v", err)
	}
	file, header, err := request.FormFile("file")
	if err != nil {
		t.Fatalf("form file: %v", err)
	}
	_ = file.Close()
	return header
}

func tinyPNG() []byte {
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

type recordingStore struct {
	savedOrgID        string
	savedName         string
	savedPath         string
	savedOriginalName string
	listOrgID         string
	listPage          int
	listSearch        string
	infoOrgID         string
	infoRequest       SaveInformationRequest
	deleteOrgID       string
	deleteID          string
}

type fakeURLFetcher struct {
	file FetchedRemoteFile
	err  error
}

func (f fakeURLFetcher) Fetch(_ context.Context, _ string, _ int64) (FetchedRemoteFile, error) {
	if f.err != nil {
		return FetchedRemoteFile{}, f.err
	}
	return f.file, nil
}

func (s *recordingStore) SaveFile(_ context.Context, orgID string, name string, path string, originalName string) (Media, error) {
	s.savedOrgID = orgID
	s.savedName = name
	s.savedPath = path
	s.savedOriginalName = originalName
	original := originalName
	return Media{ID: "media_1", Name: name, OriginalName: &original, Path: path}, nil
}

func (s *recordingStore) List(_ context.Context, orgID string, page int, search string) (ListResponse, error) {
	s.listOrgID = orgID
	s.listPage = page
	s.listSearch = search
	return ListResponse{Pages: 1, Results: []Media{{ID: "media_1", Name: "media.png", Path: "/uploads/media.png"}}}, nil
}

func (s *recordingStore) SaveInformation(_ context.Context, orgID string, req SaveInformationRequest) (Media, error) {
	s.infoOrgID = orgID
	s.infoRequest = req
	alt := req.Alt
	return Media{ID: req.ID, Name: "media.png", Path: "/uploads/media.png", Alt: &alt, ThumbnailTimestamp: req.ThumbnailTimestamp}, nil
}

func (s *recordingStore) Delete(_ context.Context, orgID string, id string) (Media, error) {
	s.deleteOrgID = orgID
	s.deleteID = id
	return Media{ID: id, Name: "media.png", Path: "/uploads/media.png"}, nil
}
