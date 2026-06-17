package httpserver

import (
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/media"
)

type mediaRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *media.Service
}

type saveMediaRequest struct {
	Name         string `json:"name"`
	OriginalName string `json:"originalName"`
}

func RegisterMediaRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *media.Service) {
	routes := mediaRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /media", routes.list)
	mux.HandleFunc("GET /media/video-options", routes.videoOptions)
	mux.HandleFunc("GET /media/generate-video/{type}/allowed", routes.generateVideoAllowed)
	mux.HandleFunc("POST /media/upload-server", routes.uploadServer)
	mux.HandleFunc("POST /media/upload-simple", routes.uploadSimple)
	mux.HandleFunc("POST /media/save-media", routes.saveMedia)
	mux.HandleFunc("POST /media/information", routes.information)
	mux.HandleFunc("POST /media/generate-image", routes.generateImage)
	mux.HandleFunc("POST /media/generate-image-with-prompt", routes.generateImage)
	mux.HandleFunc("POST /media/generate-video", routes.emptyObject)
	mux.HandleFunc("POST /media/video/function", routes.emptyObject)
	mux.HandleFunc("POST /media/{endpoint}", routes.multipartPlaceholder)
	mux.HandleFunc("DELETE /media/{id}", routes.delete)
}

func (m mediaRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, m.cfg, m.resolver)
	if !ok {
		return
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	result, err := m.service.List(r.Context(), authContext.Organization.ID, page, r.URL.Query().Get("search"))
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (m mediaRoutes) uploadServer(w http.ResponseWriter, r *http.Request) {
	authContext, header, ok := m.uploadRequestContext(w, r)
	if !ok {
		return
	}

	row, _, err := m.service.Upload(r.Context(), authContext.Organization.ID, header, false)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (m mediaRoutes) uploadSimple(w http.ResponseWriter, r *http.Request) {
	authContext, header, ok := m.uploadRequestContext(w, r)
	if !ok {
		return
	}

	preventSave := r.FormValue("preventSave") == "true"
	row, uploaded, err := m.service.Upload(r.Context(), authContext.Organization.ID, header, preventSave)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	if preventSave {
		writeJSON(w, http.StatusOK, map[string]string{"path": uploaded.Path})
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (m mediaRoutes) saveMedia(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, m.cfg, m.resolver)
	if !ok {
		return
	}

	var req saveMediaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if req.Name == "" {
		writeJSON(w, http.StatusOK, false)
		return
	}

	row, err := m.service.SaveExternal(r.Context(), authContext.Organization.ID, req.Name, req.OriginalName)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (m mediaRoutes) information(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, m.cfg, m.resolver)
	if !ok {
		return
	}

	var req media.SaveInformationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	row, err := m.service.SaveInformation(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (m mediaRoutes) delete(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, m.cfg, m.resolver)
	if !ok {
		return
	}

	row, err := m.service.Delete(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (m mediaRoutes) videoOptions(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, m.cfg, m.resolver); !ok {
		return
	}
	writeJSON(w, http.StatusOK, []any{})
}

func (m mediaRoutes) generateVideoAllowed(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, m.cfg, m.resolver); !ok {
		return
	}
	writeJSON(w, http.StatusOK, true)
}

func (m mediaRoutes) generateImage(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, m.cfg, m.resolver); !ok {
		return
	}
	writeJSON(w, http.StatusOK, false)
}

func (m mediaRoutes) emptyObject(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, m.cfg, m.resolver); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (m mediaRoutes) multipartPlaceholder(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, m.cfg, m.resolver); !ok {
		return
	}
	writeTextError(w, http.StatusNotImplemented, errors.New("multipart cloud upload is not implemented in the Go migration"))
}

func (m mediaRoutes) uploadRequestContext(w http.ResponseWriter, r *http.Request) (account.AuthContext, *multipart.FileHeader, bool) {
	authContext, ok := resolveAuthContext(w, r, m.cfg, m.resolver)
	if !ok {
		return account.AuthContext{}, nil, false
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return account.AuthContext{}, nil, false
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return account.AuthContext{}, nil, false
	}
	_ = file.Close()
	return authContext, header, true
}

func writeUploadError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, media.ErrInvalidMediaName), errors.Is(err, media.ErrUnsupportedFile), errors.Is(err, media.ErrInvalidMediaURL), errors.Is(err, media.ErrFetchMediaURL):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}
