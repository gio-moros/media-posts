package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

var ErrMultipartUnavailable = errors.New("multipart cloud upload is not configured")

type MultipartClient interface {
	CreateMultipartUpload(ctx context.Context, key string, contentType string, fileHash string) (CreateMultipartUploadResponse, error)
	PresignUploadPart(ctx context.Context, key string, uploadID string, partNumber int) (string, error)
	ListParts(ctx context.Context, key string, uploadID string) ([]MultipartPart, error)
	CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []MultipartPart) (CompleteMultipartUploadResponse, error)
	AbortMultipartUpload(ctx context.Context, key string, uploadID string) (map[string]any, error)
}

type R2Config struct {
	AccountID  string
	AccessKey  string
	SecretKey  string
	BucketName string
	BucketURL  string
}

type MultipartFile struct {
	Name string `json:"name"`
}

type CreateMultipartUploadRequest struct {
	File        MultipartFile `json:"file"`
	FileHash    string        `json:"fileHash"`
	ContentType string        `json:"contentType"`
}

type CreateMultipartUploadResponse struct {
	UploadID string `json:"uploadId"`
	Key      string `json:"key"`
}

type PartNumber struct {
	Number int `json:"number"`
}

type PrepareUploadPartsRequest struct {
	PartData struct {
		Key      string       `json:"key"`
		UploadID string       `json:"uploadId"`
		Parts    []PartNumber `json:"parts"`
	} `json:"partData"`
}

type PrepareUploadPartsResponse struct {
	PresignedURLs map[int]string `json:"presignedUrls"`
}

type SignPartRequest struct {
	Key        string `json:"key"`
	UploadID   string `json:"uploadId"`
	PartNumber any    `json:"partNumber"`
}

type SignPartResponse struct {
	URL string `json:"url"`
}

type MultipartPart struct {
	ETag       string `json:"ETag,omitempty"`
	ETagLower  string `json:"etag,omitempty"`
	PartNumber int    `json:"PartNumber,omitempty"`
	Number     int    `json:"number,omitempty"`
	Size       int64  `json:"Size,omitempty"`
}

type CompleteMultipartUploadRequest struct {
	Key      string          `json:"key"`
	UploadID string          `json:"uploadId"`
	Parts    []MultipartPart `json:"parts"`
	File     MultipartFile   `json:"file"`
}

type CompleteMultipartUploadResponse struct {
	Location string `json:"Location"`
	Bucket   string `json:"Bucket,omitempty"`
	Key      string `json:"Key,omitempty"`
	ETag     string `json:"ETag,omitempty"`
	Saved    Media  `json:"saved"`
}

type AbortMultipartUploadRequest struct {
	Key      string `json:"key"`
	UploadID string `json:"uploadId"`
}

type ListPartsRequest struct {
	Key      string `json:"key"`
	UploadID string `json:"uploadId"`
}

type R2MultipartClient struct {
	client    *s3.Client
	presigner *s3.PresignClient
	bucket    string
	bucketURL string
}

func NewR2MultipartClient(cfg R2Config) (*R2MultipartClient, error) {
	if strings.TrimSpace(cfg.AccountID) == "" || strings.TrimSpace(cfg.AccessKey) == "" || strings.TrimSpace(cfg.SecretKey) == "" || strings.TrimSpace(cfg.BucketName) == "" || strings.TrimSpace(cfg.BucketURL) == "" {
		return nil, ErrMultipartUnavailable
	}
	awsCfg := aws.Config{
		Region:      "auto",
		Credentials: aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")),
	}
	endpoint := "https://" + strings.TrimSpace(cfg.AccountID) + ".r2.cloudflarestorage.com"
	client := s3.NewFromConfig(awsCfg, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(endpoint)
		options.UsePathStyle = true
	})
	return &R2MultipartClient{
		client:    client,
		presigner: s3.NewPresignClient(client),
		bucket:    strings.TrimSpace(cfg.BucketName),
		bucketURL: strings.TrimRight(strings.TrimSpace(cfg.BucketURL), "/"),
	}, nil
}

func (s *Service) SetMultipartClient(client MultipartClient) {
	s.multipartClient = client
}

func (s *Service) CreateMultipartUpload(ctx context.Context, req CreateMultipartUploadRequest) (CreateMultipartUploadResponse, error) {
	client, err := s.requireMultipartClient()
	if err != nil {
		return CreateMultipartUploadResponse{}, err
	}
	ext, contentType, ok := allowedMultipartExtension(req.File.Name)
	if !ok {
		return CreateMultipartUploadResponse{}, ErrUnsupportedFile
	}
	key := s.idGen() + ext
	return client.CreateMultipartUpload(ctx, key, contentType, req.FileHash)
}

func (s *Service) PrepareUploadParts(ctx context.Context, req PrepareUploadPartsRequest) (PrepareUploadPartsResponse, error) {
	client, err := s.requireMultipartClient()
	if err != nil {
		return PrepareUploadPartsResponse{}, err
	}
	if strings.TrimSpace(req.PartData.Key) == "" || strings.TrimSpace(req.PartData.UploadID) == "" {
		return PrepareUploadPartsResponse{}, ErrInvalidMediaName
	}
	response := PrepareUploadPartsResponse{PresignedURLs: map[int]string{}}
	for _, part := range req.PartData.Parts {
		if part.Number <= 0 {
			return PrepareUploadPartsResponse{}, ErrInvalidMediaName
		}
		url, err := client.PresignUploadPart(ctx, req.PartData.Key, req.PartData.UploadID, part.Number)
		if err != nil {
			return PrepareUploadPartsResponse{}, err
		}
		response.PresignedURLs[part.Number] = url
	}
	return response, nil
}

func (s *Service) SignPart(ctx context.Context, req SignPartRequest) (SignPartResponse, error) {
	client, err := s.requireMultipartClient()
	if err != nil {
		return SignPartResponse{}, err
	}
	partNumber, ok := multipartPartNumber(req.PartNumber)
	if !ok || strings.TrimSpace(req.Key) == "" || strings.TrimSpace(req.UploadID) == "" {
		return SignPartResponse{}, ErrInvalidMediaName
	}
	url, err := client.PresignUploadPart(ctx, req.Key, req.UploadID, partNumber)
	if err != nil {
		return SignPartResponse{}, err
	}
	return SignPartResponse{URL: url}, nil
}

func (s *Service) ListParts(ctx context.Context, req ListPartsRequest) ([]MultipartPart, error) {
	client, err := s.requireMultipartClient()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Key) == "" || strings.TrimSpace(req.UploadID) == "" {
		return nil, ErrInvalidMediaName
	}
	return client.ListParts(ctx, req.Key, req.UploadID)
}

func (s *Service) CompleteMultipartUpload(ctx context.Context, orgID string, req CompleteMultipartUploadRequest) (CompleteMultipartUploadResponse, error) {
	client, err := s.requireMultipartClient()
	if err != nil {
		return CompleteMultipartUploadResponse{}, err
	}
	if _, _, ok := allowedMultipartExtension(req.Key); !ok {
		return CompleteMultipartUploadResponse{}, ErrUnsupportedFile
	}
	normalizedParts := normalizedMultipartParts(req.Parts)
	if strings.TrimSpace(req.Key) == "" || strings.TrimSpace(req.UploadID) == "" || len(normalizedParts) == 0 {
		return CompleteMultipartUploadResponse{}, ErrInvalidMediaName
	}
	response, err := client.CompleteMultipartUpload(ctx, req.Key, req.UploadID, normalizedParts)
	if err != nil {
		return CompleteMultipartUploadResponse{}, err
	}
	location := strings.TrimSpace(response.Location)
	if location == "" {
		location = s.externalURL(req.Key)
	}
	name := filepath.Base(req.Key)
	originalName := req.File.Name
	if originalName == "" {
		originalName = name
	}
	saved, err := s.SaveExternal(ctx, orgID, name, originalName)
	if err != nil {
		return CompleteMultipartUploadResponse{}, err
	}
	response.Location = location
	response.Saved = saved
	return response, nil
}

func (s *Service) AbortMultipartUpload(ctx context.Context, req AbortMultipartUploadRequest) (map[string]any, error) {
	client, err := s.requireMultipartClient()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Key) == "" || strings.TrimSpace(req.UploadID) == "" {
		return nil, ErrInvalidMediaName
	}
	return client.AbortMultipartUpload(ctx, req.Key, req.UploadID)
}

func (s *Service) requireMultipartClient() (MultipartClient, error) {
	if s.multipartClient == nil {
		return nil, ErrMultipartUnavailable
	}
	return s.multipartClient, nil
}

func (c *R2MultipartClient) CreateMultipartUpload(ctx context.Context, key string, contentType string, fileHash string) (CreateMultipartUploadResponse, error) {
	input := &s3.CreateMultipartUploadInput{
		Bucket:      aws.String(c.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	}
	if strings.TrimSpace(fileHash) != "" {
		input.Metadata = map[string]string{"x-amz-meta-file-hash": fileHash}
	}
	output, err := c.client.CreateMultipartUpload(ctx, input)
	if err != nil {
		return CreateMultipartUploadResponse{}, err
	}
	return CreateMultipartUploadResponse{UploadID: aws.ToString(output.UploadId), Key: aws.ToString(output.Key)}, nil
}

func (c *R2MultipartClient) PresignUploadPart(ctx context.Context, key string, uploadID string, partNumber int) (string, error) {
	output, err := c.presigner.PresignUploadPart(ctx, &s3.UploadPartInput{
		Bucket:     aws.String(c.bucket),
		Key:        aws.String(key),
		UploadId:   aws.String(uploadID),
		PartNumber: aws.Int32(int32(partNumber)),
	}, s3.WithPresignExpires(time.Hour))
	if err != nil {
		return "", err
	}
	return output.URL, nil
}

func (c *R2MultipartClient) ListParts(ctx context.Context, key string, uploadID string) ([]MultipartPart, error) {
	output, err := c.client.ListParts(ctx, &s3.ListPartsInput{
		Bucket:   aws.String(c.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	})
	if err != nil {
		return nil, err
	}
	parts := make([]MultipartPart, 0, len(output.Parts))
	for _, part := range output.Parts {
		parts = append(parts, MultipartPart{
			ETag:       aws.ToString(part.ETag),
			PartNumber: int(aws.ToInt32(part.PartNumber)),
			Size:       aws.ToInt64(part.Size),
		})
	}
	return parts, nil
}

func (c *R2MultipartClient) CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []MultipartPart) (CompleteMultipartUploadResponse, error) {
	completedParts := make([]types.CompletedPart, 0, len(parts))
	for _, part := range parts {
		partNumber := part.NormalizedPartNumber()
		etag := part.NormalizedETag()
		completedParts = append(completedParts, types.CompletedPart{ETag: aws.String(etag), PartNumber: aws.Int32(int32(partNumber))})
	}
	output, err := c.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:   aws.String(c.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: completedParts,
		},
	})
	if err != nil {
		return CompleteMultipartUploadResponse{}, err
	}
	if err := c.validateCompletedObject(ctx, key); err != nil {
		return CompleteMultipartUploadResponse{}, err
	}
	location := aws.ToString(output.Location)
	if c.bucketURL != "" {
		location = c.bucketURL + "/" + strings.TrimLeft(key, "/")
	}
	return CompleteMultipartUploadResponse{
		Location: location,
		Bucket:   aws.ToString(output.Bucket),
		Key:      aws.ToString(output.Key),
		ETag:     aws.ToString(output.ETag),
	}, nil
}

func (c *R2MultipartClient) AbortMultipartUpload(ctx context.Context, key string, uploadID string) (map[string]any, error) {
	_, err := c.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(c.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (c *R2MultipartClient) validateCompletedObject(ctx context.Context, key string) error {
	_, expectedMime, ok := allowedMultipartExtension(key)
	if !ok {
		return ErrUnsupportedFile
	}
	output, err := c.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
		Range:  aws.String("bytes=0-4100"),
	})
	if err != nil {
		return err
	}
	defer output.Body.Close()
	prefix, err := io.ReadAll(output.Body)
	if err != nil {
		return err
	}
	if detectMultipartMime(prefix) == expectedMime {
		return nil
	}
	_, deleteErr := c.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if deleteErr != nil {
		return errors.Join(ErrUnsupportedFile, deleteErr)
	}
	return ErrUnsupportedFile
}

func (p MultipartPart) NormalizedPartNumber() int {
	if p.PartNumber > 0 {
		return p.PartNumber
	}
	return p.Number
}

func (p MultipartPart) NormalizedETag() string {
	if p.ETag != "" {
		return p.ETag
	}
	return p.ETagLower
}

func normalizedMultipartParts(parts []MultipartPart) []MultipartPart {
	normalized := make([]MultipartPart, 0, len(parts))
	for _, part := range parts {
		if part.NormalizedPartNumber() <= 0 || part.NormalizedETag() == "" {
			continue
		}
		normalized = append(normalized, MultipartPart{ETag: part.NormalizedETag(), PartNumber: part.NormalizedPartNumber()})
	}
	return normalized
}

func multipartPartNumber(value any) (int, bool) {
	switch typed := value.(type) {
	case float64:
		return int(typed), typed > 0
	case int:
		return typed, typed > 0
	case string:
		parsed, err := strconv.Atoi(typed)
		return parsed, err == nil && parsed > 0
	default:
		return 0, false
	}
}

func allowedMultipartExtension(filename string) (string, string, bool) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	contentType, ok := allowedMultipartExtToMime[ext]
	return ext, contentType, ok
}

var allowedMultipartExtToMime = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".bmp":  "image/bmp",
	".tif":  "image/tiff",
	".tiff": "image/tiff",
	".mp4":  "video/mp4",
}

func detectMultipartMime(prefix []byte) string {
	switch {
	case hasPrefixBytes(prefix, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case hasPrefixBytes(prefix, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}):
		return "image/png"
	case hasPrefixString(prefix, "GIF87a"), hasPrefixString(prefix, "GIF89a"):
		return "image/gif"
	case len(prefix) >= 12 && string(prefix[0:4]) == "RIFF" && string(prefix[8:12]) == "WEBP":
		return "image/webp"
	case hasPrefixString(prefix, "BM"):
		return "image/bmp"
	case hasPrefixBytes(prefix, []byte{'I', 'I', 0x2a, 0x00}), hasPrefixBytes(prefix, []byte{'M', 'M', 0x00, 0x2a}):
		return "image/tiff"
	case isISOBaseMedia(prefix) && hasFtypBrand(prefix, "avif", "avis"):
		return "image/avif"
	case isISOBaseMedia(prefix):
		return "video/mp4"
	default:
		return ""
	}
}

func hasPrefixBytes(value []byte, prefix []byte) bool {
	return len(value) >= len(prefix) && bytes.Equal(value[:len(prefix)], prefix)
}

func hasPrefixString(value []byte, prefix string) bool {
	return len(value) >= len(prefix) && string(value[:len(prefix)]) == prefix
}

func isISOBaseMedia(prefix []byte) bool {
	return len(prefix) >= 12 && string(prefix[4:8]) == "ftyp"
}

func hasFtypBrand(prefix []byte, brands ...string) bool {
	if !isISOBaseMedia(prefix) {
		return false
	}
	searchEnd := min(len(prefix), 128)
	brandRegion := prefix[8:searchEnd]
	for _, brand := range brands {
		if bytes.Contains(brandRegion, []byte(brand)) {
			return true
		}
	}
	return false
}

func (r R2Config) String() string {
	return fmt.Sprintf("account=%s bucket=%s url=%s", r.AccountID, r.BucketName, r.BucketURL)
}
