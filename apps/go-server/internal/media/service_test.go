package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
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

func TestServiceGenerateImageReturnsDataURLAndCanPersistPromptImage(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store, t.TempDir(), "http://frontend.local", "")
	service.now = func() time.Time { return time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC) }
	service.idGen = func() string { return "generated123" }

	dataURL := service.GenerateImageDataURL(context.Background(), "launch image")
	if !strings.HasPrefix(dataURL.Output, "data:image/png;base64,") {
		t.Fatalf("expected generated PNG data URL, got %#v", dataURL)
	}

	row, err := service.GenerateImageWithPrompt(context.Background(), "org_1", "launch image")
	if err != nil {
		t.Fatalf("generate image with prompt: %v", err)
	}
	expectedPath := "http://frontend.local/uploads/2026/06/17/generated123.png"
	if row.Path != expectedPath || store.savedOrgID != "org_1" || store.savedName != "generated123.png" || store.savedOriginalName != "generated-image.png" {
		t.Fatalf("unexpected generated image row=%#v store=%#v", row, store)
	}
}

func TestServiceGenerateImageUsesConfiguredGenerator(t *testing.T) {
	store := &recordingStore{}
	generated := tinyPNG()
	service := NewService(store, t.TempDir(), "http://frontend.local", "")
	service.now = func() time.Time { return time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC) }
	service.idGen = func() string { return "generated456" }
	service.SetImageGenerator(&fakeImageGenerator{image: generated})

	dataURL := service.GenerateImageDataURL(context.Background(), "launch image")
	if dataURL.Output != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(generated) {
		t.Fatalf("expected generated image data URL, got %#v", dataURL)
	}

	row, err := service.GenerateImageWithPrompt(context.Background(), "org_1", "launch image")
	if err != nil {
		t.Fatalf("generate image with prompt: %v", err)
	}
	if row.Path != "http://frontend.local/uploads/2026/06/17/generated456.png" || store.savedName != "generated456.png" {
		t.Fatalf("unexpected generated image row=%#v store=%#v", row, store)
	}
}

func TestServiceGenerateImageFallsBackWhenGeneratorFails(t *testing.T) {
	service := NewService(&recordingStore{}, t.TempDir(), "", "")
	service.SetImageGenerator(&fakeImageGenerator{err: ErrImageGeneration})

	dataURL := service.GenerateImageDataURL(context.Background(), "launch image")
	if dataURL.Output != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(localGeneratedPNG()) {
		t.Fatalf("expected local fallback image, got %#v", dataURL)
	}
}

func TestOpenAIImageGeneratorUsesImageGenerationAPI(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.String() != "https://api.openai.com/v1/images/generations" {
			t.Fatalf("unexpected request: %s %s", req.Method, req.URL.String())
		}
		if req.Header.Get("Authorization") != "Bearer sk-test" {
			t.Fatalf("unexpected auth header: %q", req.Header.Get("Authorization"))
		}
		var body map[string]any
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if body["model"] != "gpt-image-1" || body["prompt"] != "launch image" || body["size"] != "1024x1024" {
			t.Fatalf("unexpected request body: %#v", body)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(tinyPNG()) + `"}]}`)),
		}, nil
	})}
	generator := NewOpenAIImageGeneratorWithHTTPClient("sk-test", "", client)

	got, err := generator.Generate(context.Background(), "launch image")
	if err != nil {
		t.Fatalf("generate image: %v", err)
	}
	if !bytes.Equal(got, tinyPNG()) {
		t.Fatalf("unexpected generated image bytes: %#v", got)
	}
}

func TestServiceMultipartUploadLifecycleUsesClientAndSavesCompletedMedia(t *testing.T) {
	store := &recordingStore{}
	client := &fakeMultipartClient{}
	service := NewService(store, t.TempDir(), "http://frontend.local", "https://bucket.local")
	service.idGen = func() string { return "r2key" }
	service.SetMultipartClient(client)

	created, err := service.CreateMultipartUpload(context.Background(), CreateMultipartUploadRequest{
		File:     MultipartFile{Name: "video.mp4"},
		FileHash: "hash_1",
	})
	if err != nil {
		t.Fatalf("create multipart: %v", err)
	}
	if created.UploadID != "upload_1" || created.Key != "r2key.mp4" || client.createdContentType != "video/mp4" || client.createdFileHash != "hash_1" {
		t.Fatalf("unexpected create result=%#v client=%#v", created, client)
	}

	prepared, err := service.PrepareUploadParts(context.Background(), PrepareUploadPartsRequest{PartData: struct {
		Key      string       `json:"key"`
		UploadID string       `json:"uploadId"`
		Parts    []PartNumber `json:"parts"`
	}{Key: "r2key.mp4", UploadID: "upload_1", Parts: []PartNumber{{Number: 1}, {Number: 2}}}})
	if err != nil {
		t.Fatalf("prepare parts: %v", err)
	}
	if prepared.PresignedURLs[2] != "https://upload.local/r2key.mp4/2" {
		t.Fatalf("unexpected prepared parts: %#v", prepared)
	}

	completed, err := service.CompleteMultipartUpload(context.Background(), "org_1", CompleteMultipartUploadRequest{
		Key:      "r2key.mp4",
		UploadID: "upload_1",
		File:     MultipartFile{Name: "Original.mp4"},
		Parts:    []MultipartPart{{ETag: "etag_1", PartNumber: 1}},
	})
	if err != nil {
		t.Fatalf("complete multipart: %v", err)
	}
	if completed.Location != "https://bucket.local/r2key.mp4" || completed.Saved.ID != "media_1" {
		t.Fatalf("unexpected complete result: %#v", completed)
	}
	if store.savedOrgID != "org_1" || store.savedName != "r2key.mp4" || store.savedPath != "https://bucket.local/r2key.mp4" || store.savedOriginalName != "Original.mp4" {
		t.Fatalf("unexpected saved media: %#v", store)
	}
}

func TestServiceMultipartRejectsUnsupportedExtensions(t *testing.T) {
	service := NewService(&recordingStore{}, t.TempDir(), "", "")
	service.SetMultipartClient(&fakeMultipartClient{})

	if _, err := service.CreateMultipartUpload(context.Background(), CreateMultipartUploadRequest{File: MultipartFile{Name: "archive.zip"}}); !errors.Is(err, ErrUnsupportedFile) {
		t.Fatalf("expected ErrUnsupportedFile, got %v", err)
	}
	if _, err := service.CompleteMultipartUpload(context.Background(), "org_1", CompleteMultipartUploadRequest{Key: "archive.zip", UploadID: "upload_1", Parts: []MultipartPart{{ETag: "etag", PartNumber: 1}}}); !errors.Is(err, ErrUnsupportedFile) {
		t.Fatalf("expected ErrUnsupportedFile on complete, got %v", err)
	}
}

func TestDetectMultipartMimeSupportsAllowedUploadTypes(t *testing.T) {
	cases := map[string]struct {
		prefix []byte
		want   string
	}{
		"jpeg": {prefix: []byte{0xff, 0xd8, 0xff, 0xe0}, want: "image/jpeg"},
		"png":  {prefix: []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}, want: "image/png"},
		"gif":  {prefix: []byte("GIF89a"), want: "image/gif"},
		"webp": {prefix: []byte("RIFF\x00\x00\x00\x00WEBP"), want: "image/webp"},
		"avif": {prefix: []byte("\x00\x00\x00\x18ftypavif\x00\x00\x00\x00avif"), want: "image/avif"},
		"bmp":  {prefix: []byte("BM\x00\x00"), want: "image/bmp"},
		"tiff": {prefix: []byte{'I', 'I', 0x2a, 0x00}, want: "image/tiff"},
		"mp4":  {prefix: []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), want: "video/mp4"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := detectMultipartMime(tc.prefix); got != tc.want {
				t.Fatalf("expected %q, got %q", tc.want, got)
			}
		})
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

type fakeImageGenerator struct {
	image []byte
	err   error
}

type fakeMultipartClient struct {
	createdKey         string
	createdContentType string
	createdFileHash    string
	completedKey       string
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f fakeURLFetcher) Fetch(_ context.Context, _ string, _ int64) (FetchedRemoteFile, error) {
	if f.err != nil {
		return FetchedRemoteFile{}, f.err
	}
	return f.file, nil
}

func (f *fakeImageGenerator) Generate(_ context.Context, _ string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.image, nil
}

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func (f *fakeMultipartClient) CreateMultipartUpload(_ context.Context, key string, contentType string, fileHash string) (CreateMultipartUploadResponse, error) {
	f.createdKey = key
	f.createdContentType = contentType
	f.createdFileHash = fileHash
	return CreateMultipartUploadResponse{UploadID: "upload_1", Key: key}, nil
}

func (f *fakeMultipartClient) PresignUploadPart(_ context.Context, key string, _ string, partNumber int) (string, error) {
	return "https://upload.local/" + key + "/" + string(rune('0'+partNumber)), nil
}

func (f *fakeMultipartClient) ListParts(_ context.Context, _ string, _ string) ([]MultipartPart, error) {
	return []MultipartPart{{ETag: "etag_1", PartNumber: 1, Size: 10}}, nil
}

func (f *fakeMultipartClient) CompleteMultipartUpload(_ context.Context, key string, _ string, _ []MultipartPart) (CompleteMultipartUploadResponse, error) {
	f.completedKey = key
	return CompleteMultipartUploadResponse{Location: "https://bucket.local/" + key, Key: key}, nil
}

func (f *fakeMultipartClient) AbortMultipartUpload(_ context.Context, _ string, _ string) (map[string]any, error) {
	return map[string]any{}, nil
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
