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
	mux.HandleFunc("POST /media/{endpoint}", routes.multipartUpload)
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
	authContext, ok := resolveAuthContext(w, r, m.cfg, m.resolver)
	if !ok {
		return
	}

	var req media.GenerateImageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	if r.URL.Path == "/media/generate-image-with-prompt" {
		row, err := m.service.GenerateImageWithPrompt(r.Context(), authContext.Organization.ID, req.Prompt)
		if err != nil {
			writeUploadError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, row)
		return
	}
	writeJSON(w, http.StatusOK, m.service.GenerateImageDataURL(r.Context(), req.Prompt))
}

func (m mediaRoutes) emptyObject(w http.ResponseWriter, r *http.Request) {
	if _, ok := resolveAuthContext(w, r, m.cfg, m.resolver); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (m mediaRoutes) multipartUpload(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, m.cfg, m.resolver)
	if !ok {
		return
	}
	endpoint := r.PathValue("endpoint")
	switch endpoint {
	case "create-multipart-upload":
		var req media.CreateMultipartUploadRequest
		if !decodeMultipartRequest(w, r, &req) {
			return
		}
		result, err := m.service.CreateMultipartUpload(r.Context(), req)
		writeMultipartResult(w, result, err)
	case "prepare-upload-parts":
		var req media.PrepareUploadPartsRequest
		if !decodeMultipartRequest(w, r, &req) {
			return
		}
		result, err := m.service.PrepareUploadParts(r.Context(), req)
		writeMultipartResult(w, result, err)
	case "list-parts":
		var req media.ListPartsRequest
		if !decodeMultipartRequest(w, r, &req) {
			return
		}
		result, err := m.service.ListParts(r.Context(), req)
		writeMultipartResult(w, result, err)
	case "sign-part":
		var req media.SignPartRequest
		if !decodeMultipartRequest(w, r, &req) {
			return
		}
		result, err := m.service.SignPart(r.Context(), req)
		writeMultipartResult(w, result, err)
	case "abort-multipart-upload":
		var req media.AbortMultipartUploadRequest
		if !decodeMultipartRequest(w, r, &req) {
			return
		}
		result, err := m.service.AbortMultipartUpload(r.Context(), req)
		writeMultipartResult(w, result, err)
	case "complete-multipart-upload":
		var req media.CompleteMultipartUploadRequest
		if !decodeMultipartRequest(w, r, &req) {
			return
		}
		result, err := m.service.CompleteMultipartUpload(r.Context(), authContext.Organization.ID, req)
		writeMultipartResult(w, result, err)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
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
	case errors.Is(err, media.ErrMultipartUnavailable):
		writeTextError(w, http.StatusNotImplemented, err)
	default:
		writeTextError(w, http.StatusInternalServerError, err)
	}
}

func decodeMultipartRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func writeMultipartResult(w http.ResponseWriter, result any, err error) {
	if err != nil {
		writeUploadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
