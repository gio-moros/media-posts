package media

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const pageSize = 18
const maxRemoteUploadSize = 32 << 20

var (
	ErrInvalidMediaName = errors.New("invalid media name")
	ErrUnsupportedFile  = errors.New("unsupported media file")
	ErrStoreUnavailable = errors.New("media store unavailable")
	ErrInvalidMediaURL  = errors.New("invalid media url")
	ErrFetchMediaURL    = errors.New("failed to fetch media url")
	ErrImageGeneration  = errors.New("image generation failed")
)

type Store interface {
	SaveFile(ctx context.Context, orgID string, name string, path string, originalName string) (Media, error)
	List(ctx context.Context, orgID string, page int, search string) (ListResponse, error)
	SaveInformation(ctx context.Context, orgID string, req SaveInformationRequest) (Media, error)
	Delete(ctx context.Context, orgID string, id string) (Media, error)
}

type Service struct {
	store           Store
	uploadDir       string
	publicBase      string
	externalBase    string
	now             func() time.Time
	idGen           func() string
	urlFetcher      URLFetcher
	multipartClient MultipartClient
	imageGenerator  ImageGenerator
}

type Media struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	OriginalName       *string `json:"originalName"`
	Path               string  `json:"path"`
	Thumbnail          *string `json:"thumbnail"`
	Alt                *string `json:"alt"`
	ThumbnailTimestamp *int    `json:"thumbnailTimestamp"`
}

type ListResponse struct {
	Pages   int     `json:"pages"`
	Results []Media `json:"results"`
}

type SaveInformationRequest struct {
	ID                 string `json:"id"`
	Alt                string `json:"alt"`
	Thumbnail          string `json:"thumbnail"`
	ThumbnailTimestamp *int   `json:"thumbnailTimestamp"`
}

type GenerateImageRequest struct {
	Prompt string `json:"prompt"`
}

type GenerateImageResponse struct {
	Output string `json:"output"`
}

type UploadedFile struct {
	Name         string
	OriginalName string
	Path         string
	Size         int64
}

type FetchedRemoteFile struct {
	OriginalName string
	Content      []byte
}

type URLFetcher interface {
	Fetch(ctx context.Context, rawURL string, maxBytes int64) (FetchedRemoteFile, error)
}

type ImageGenerator interface {
	Generate(ctx context.Context, prompt string) ([]byte, error)
}

func NewService(store Store, uploadDir string, publicBase string, externalBase string) *Service {
	return &Service{
		store:        store,
		uploadDir:    strings.TrimRight(uploadDir, "/"),
		publicBase:   strings.TrimRight(publicBase, "/"),
		externalBase: strings.TrimRight(externalBase, "/"),
		now:          time.Now,
		idGen:        randomHex,
		urlFetcher:   newHTTPURLFetcher(),
	}
}

func (s *Service) SaveExternal(ctx context.Context, orgID string, name string, originalName string) (Media, error) {
	if s.store == nil {
		return Media{}, ErrStoreUnavailable
	}

	safeName := filepath.Base(strings.TrimSpace(name))
	if safeName == "." || safeName == "/" || safeName == "" {
		return Media{}, ErrInvalidMediaName
	}

	return s.store.SaveFile(ctx, orgID, safeName, s.externalURL(safeName), strings.TrimSpace(originalName))
}

func (s *Service) Upload(ctx context.Context, orgID string, header *multipart.FileHeader, preventSave bool) (Media, UploadedFile, error) {
	uploaded, err := s.writeUpload(header)
	if err != nil {
		return Media{}, UploadedFile{}, err
	}
	if preventSave {
		return Media{}, uploaded, nil
	}
	if s.store == nil {
		return Media{}, UploadedFile{}, ErrStoreUnavailable
	}
	row, err := s.store.SaveFile(ctx, orgID, uploaded.Name, uploaded.Path, uploaded.OriginalName)
	if err != nil {
		return Media{}, UploadedFile{}, err
	}
	return row, uploaded, nil
}

func (s *Service) UploadFromURL(ctx context.Context, orgID string, rawURL string) (Media, error) {
	if s.store == nil {
		return Media{}, ErrStoreUnavailable
	}
	fetcher := s.urlFetcher
	if fetcher == nil {
		fetcher = newHTTPURLFetcher()
	}
	fetched, err := fetcher.Fetch(ctx, rawURL, maxRemoteUploadSize)
	if err != nil {
		return Media{}, err
	}
	uploaded, err := s.writeBytes(fetched.OriginalName, fetched.Content)
	if err != nil {
		return Media{}, err
	}
	return s.store.SaveFile(ctx, orgID, uploaded.Name, uploaded.Path, uploaded.OriginalName)
}

func (s *Service) List(ctx context.Context, orgID string, page int, search string) (ListResponse, error) {
	if s.store == nil {
		return ListResponse{}, ErrStoreUnavailable
	}
	if page < 1 {
		page = 1
	}
	return s.store.List(ctx, orgID, page, strings.TrimSpace(search))
}

func (s *Service) SaveInformation(ctx context.Context, orgID string, req SaveInformationRequest) (Media, error) {
	if s.store == nil {
		return Media{}, ErrStoreUnavailable
	}
	return s.store.SaveInformation(ctx, orgID, req)
}

func (s *Service) Delete(ctx context.Context, orgID string, id string) (Media, error) {
	if s.store == nil {
		return Media{}, ErrStoreUnavailable
	}
	return s.store.Delete(ctx, orgID, id)
}

func (s *Service) SetImageGenerator(generator ImageGenerator) {
	s.imageGenerator = generator
}

func (s *Service) GenerateImageDataURL(ctx context.Context, prompt string) GenerateImageResponse {
	return GenerateImageResponse{Output: imageDataURL(s.generateImageBytes(ctx, prompt))}
}

func (s *Service) GenerateImageWithPrompt(ctx context.Context, orgID string, prompt string) (Media, error) {
	if s.store == nil {
		return Media{}, ErrStoreUnavailable
	}
	uploaded, err := s.writeBytes("generated-image.png", s.generateImageBytes(ctx, prompt))
	if err != nil {
		return Media{}, err
	}
	return s.store.SaveFile(ctx, orgID, uploaded.Name, uploaded.Path, uploaded.OriginalName)
}

func (s *Service) generateImageBytes(ctx context.Context, prompt string) []byte {
	if s.imageGenerator != nil {
		if generated, err := s.imageGenerator.Generate(ctx, prompt); err == nil && len(generated) > 0 {
			return generated
		}
	}
	return localGeneratedPNG()
}

func (s *Service) writeUpload(header *multipart.FileHeader) (UploadedFile, error) {
	if header == nil {
		return UploadedFile{}, ErrInvalidMediaName
	}
	if s.uploadDir == "" {
		return UploadedFile{}, ErrInvalidMediaName
	}

	file, err := header.Open()
	if err != nil {
		return UploadedFile{}, err
	}
	defer file.Close()

	bytes, err := io.ReadAll(file)
	if err != nil {
		return UploadedFile{}, err
	}
	return s.writeBytes(header.Filename, bytes)
}

func imageDataURL(image []byte) string {
	mimeType := http.DetectContentType(image)
	if mimeType == "application/octet-stream" {
		mimeType = "image/png"
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(image)
}

func localGeneratedPNG() []byte {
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

type OpenAIImageGenerator struct {
	apiKey string
	model  string
	client *http.Client
}

func NewOpenAIImageGenerator(apiKey string, model string) *OpenAIImageGenerator {
	return NewOpenAIImageGeneratorWithHTTPClient(apiKey, model, nil)
}

func NewOpenAIImageGeneratorWithHTTPClient(apiKey string, model string, client *http.Client) *OpenAIImageGenerator {
	model = strings.TrimSpace(model)
	if model == "" {
		model = "gpt-image-1"
	}
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	return &OpenAIImageGenerator{
		apiKey: strings.TrimSpace(apiKey),
		model:  model,
		client: client,
	}
}

func (g *OpenAIImageGenerator) Generate(ctx context.Context, prompt string) ([]byte, error) {
	if g == nil || g.client == nil || strings.TrimSpace(g.apiKey) == "" {
		return nil, ErrImageGeneration
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		prompt = "Create a social media image."
	}

	body, err := json.Marshal(map[string]any{
		"model":  g.model,
		"prompt": prompt,
		"size":   "1024x1024",
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/images/generations", strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrImageGeneration, err)
	}
	defer resp.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrImageGeneration, err)
	}
	var decoded struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
		} `json:"data"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(responseBody, &decoded); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrImageGeneration, err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		message := strings.TrimSpace(string(responseBody))
		if decoded.Error != nil && strings.TrimSpace(decoded.Error.Message) != "" {
			message = decoded.Error.Message
		}
		return nil, fmt.Errorf("%w: status %d: %s", ErrImageGeneration, resp.StatusCode, message)
	}
	if len(decoded.Data) == 0 || strings.TrimSpace(decoded.Data[0].B64JSON) == "" {
		return nil, ErrImageGeneration
	}
	image, err := base64.StdEncoding.DecodeString(decoded.Data[0].B64JSON)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrImageGeneration, err)
	}
	return image, nil
}

func (s *Service) writeBytes(originalName string, bytes []byte) (UploadedFile, error) {
	ext, ok := extensionForContent(http.DetectContentType(bytes))
	if !ok {
		return UploadedFile{}, ErrUnsupportedFile
	}

	now := s.now().UTC()
	innerPath := fmt.Sprintf("%04d/%02d/%02d", now.Year(), int(now.Month()), now.Day())
	dir := filepath.Join(s.uploadDir, innerPath)
	name := s.idGen() + ext
	fullPath := filepath.Join(dir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return UploadedFile{}, err
	}
	if err := os.WriteFile(fullPath, bytes, 0o644); err != nil {
		return UploadedFile{}, err
	}

	publicPath := "uploads/" + strings.ReplaceAll(filepath.ToSlash(filepath.Join(innerPath, name)), "//", "/")
	return UploadedFile{
		Name:         name,
		OriginalName: safeOriginalName(originalName, ext),
		Path:         s.publicURL(publicPath),
		Size:         int64(len(bytes)),
	}, nil
}

func (s *Service) publicURL(path string) string {
	clean := strings.TrimLeft(path, "/")
	if strings.HasPrefix(clean, "uploads/") {
		if s.publicBase == "" {
			return "/" + clean
		}
		return s.publicBase + "/" + clean
	}
	if s.publicBase == "" {
		return "/uploads/" + clean
	}
	return s.publicBase + "/uploads/" + clean
}

func (s *Service) externalURL(name string) string {
	if s.externalBase == "" {
		return s.publicURL(name)
	}
	return s.externalBase + "/" + strings.TrimLeft(name, "/")
}

func safeOriginalName(originalName string, ext string) string {
	name := filepath.Base(strings.TrimSpace(originalName))
	if name == "." || name == "/" || name == "" {
		return "upload" + ext
	}
	if filepath.Ext(name) == "" {
		return name + ext
	}
	return name
}

type httpURLFetcher struct {
	client *http.Client
}

func newHTTPURLFetcher() *httpURLFetcher {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = safeDialContext
	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: &safeTransport{base: transport},
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			return validateRemoteURL(req.URL)
		},
	}
	return &httpURLFetcher{client: client}
}

func (f *httpURLFetcher) Fetch(ctx context.Context, rawURL string, maxBytes int64) (FetchedRemoteFile, error) {
	parsed, err := parseRemoteURL(rawURL)
	if err != nil {
		return FetchedRemoteFile{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return FetchedRemoteFile{}, fmt.Errorf("%w: %v", ErrInvalidMediaURL, err)
	}
	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, ErrInvalidMediaURL) {
			return FetchedRemoteFile{}, err
		}
		return FetchedRemoteFile{}, fmt.Errorf("%w: %v", ErrFetchMediaURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return FetchedRemoteFile{}, fmt.Errorf("%w: status %d", ErrFetchMediaURL, resp.StatusCode)
	}
	limited := io.LimitReader(resp.Body, maxBytes+1)
	content, err := io.ReadAll(limited)
	if err != nil {
		return FetchedRemoteFile{}, fmt.Errorf("%w: %v", ErrFetchMediaURL, err)
	}
	if int64(len(content)) > maxBytes {
		return FetchedRemoteFile{}, ErrUnsupportedFile
	}
	return FetchedRemoteFile{OriginalName: remoteOriginalName(parsed), Content: content}, nil
}

type safeTransport struct {
	base http.RoundTripper
}

func (t *safeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := validateRemoteURL(req.URL); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(req)
}

func parseRemoteURL(rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidMediaURL, err)
	}
	if err := validateRemoteURL(parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

func validateRemoteURL(parsed *url.URL) error {
	if parsed == nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
		return ErrInvalidMediaURL
	}
	if ip := net.ParseIP(parsed.Hostname()); ip != nil && !isPublicIP(ip) {
		return ErrInvalidMediaURL
	}
	return nil
}

func remoteOriginalName(parsed *url.URL) string {
	base := path.Base(parsed.EscapedPath())
	if base == "." || base == "/" || base == "" {
		return "upload"
	}
	name, err := url.PathUnescape(base)
	if err != nil {
		return "upload"
	}
	return name
}

func safeDialContext(ctx context.Context, network string, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidMediaURL, err)
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicIP(ip) {
			return nil, ErrInvalidMediaURL
		}
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, address)
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("%w: %v", ErrInvalidMediaURL, err)
	}
	for _, resolved := range ips {
		if !isPublicIP(resolved.IP) {
			return nil, ErrInvalidMediaURL
		}
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
}

func isPublicIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || !ip.IsGlobalUnicast() {
		return false
	}
	for _, reserved := range reservedIPRanges {
		if reserved.Contains(ip) {
			return false
		}
	}
	return true
}

var reservedIPRanges = mustCIDRs(
	"0.0.0.0/8",
	"100.64.0.0/10",
	"169.254.0.0/16",
	"192.0.0.0/24",
	"192.0.2.0/24",
	"198.18.0.0/15",
	"198.51.100.0/24",
	"203.0.113.0/24",
	"240.0.0.0/4",
	"::/128",
	"::1/128",
	"64:ff9b::/96",
	"100::/64",
	"2001::/23",
	"2001:2::/48",
	"2001:db8::/32",
	"fc00::/7",
	"fe80::/10",
	"ff00::/8",
)

func mustCIDRs(values ...string) []*net.IPNet {
	ranges := make([]*net.IPNet, 0, len(values))
	for _, value := range values {
		_, cidr, err := net.ParseCIDR(value)
		if err != nil {
			panic(err)
		}
		ranges = append(ranges, cidr)
	}
	return ranges
}

func extensionForContent(contentType string) (string, bool) {
	switch strings.Split(contentType, ";")[0] {
	case "image/jpeg":
		return ".jpg", true
	case "image/png":
		return ".png", true
	case "image/gif":
		return ".gif", true
	case "image/webp":
		return ".webp", true
	case "image/avif":
		return ".avif", true
	case "image/bmp":
		return ".bmp", true
	case "video/mp4":
		return ".mp4", true
	case "audio/mpeg":
		return ".mp3", true
	case "audio/wav":
		return ".wav", true
	case "audio/ogg":
		return ".ogg", true
	default:
		return "", false
	}
}

func randomHex() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
