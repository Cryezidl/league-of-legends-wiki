package httpapi

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/localmedia"
	"runeterra-wiki/internal/usecase"
)

//go:embed openapi.yaml
var openAPI string

type ImageReader interface {
	Open(key string) (*os.File, error)
}

type publicHandler struct {
	service usecase.Public
	images  ImageReader
}

func RegisterPublic(mux *http.ServeMux, service usecase.Public, images ImageReader) {
	h := publicHandler{service: service, images: images}
	mux.HandleFunc("GET /api/articles", h.search)
	mux.HandleFunc("GET /api/articles/{slug}", h.article)
	mux.HandleFunc("GET /api/timeline", h.timeline)
	mux.HandleFunc("GET /api/map/markers", h.mapPoints)
	mux.HandleFunc("GET /api/media/{id}", h.mediaFile)
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = io.WriteString(w, openAPI)
	})
}

func (h publicHandler) search(w http.ResponseWriter, r *http.Request) {
	query, page, err := paginatedQuery(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	cards, err := h.service.Search(r.Context(), usecase.ArticleFilter{
		Query: query.Get("q"), Kind: domain.ArticleKind(query.Get("type")), RegionSlug: query.Get("region"), Page: page,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	items := make([]articleSearchCard, 0, len(cards))
	for _, card := range cards {
		items = append(items, imageCardResponse(card))
	}
	writeJSON(w, http.StatusOK, itemList[articleSearchCard]{Items: items})
}

func (h publicHandler) article(w http.ResponseWriter, r *http.Request) {
	page, err := h.service.Article(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, articleResponse(page))
}

func (h publicHandler) timeline(w http.ResponseWriter, r *http.Request) {
	query, page, err := paginatedQuery(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	timeline, err := h.service.Timeline(r.Context(), usecase.TimelineFilter{
		RegionSlug: query.Get("region"), CharacterSlug: query.Get("character"), Page: page,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	items := make([]timelineEntry, 0, len(timeline))
	for _, entry := range timeline {
		items = append(items, timelineEntry{Article: cardResponse(entry.Article), TimeLabel: entry.TimeLabel, Order: entry.Order})
	}
	writeJSON(w, http.StatusOK, itemList[timelineEntry]{Items: items})
}

func (h publicHandler) mapPoints(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeError(w, r, usecase.ErrInvalidInput)
		return
	}
	points, err := h.service.MapPoints(r.Context(), query.Get("region"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	items := make([]mapPoint, 0, len(points))
	for _, point := range points {
		items = append(items, mapPoint{Article: cardResponse(point.Article), X: point.X, Y: point.Y})
	}
	writeJSON(w, http.StatusOK, itemList[mapPoint]{Items: items})
}

func (h publicHandler) mediaFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, r, usecase.ErrInvalidInput)
		return
	}
	key, err := h.service.FileKey(r.Context(), domain.MediaID(id))
	if err != nil {
		writeError(w, r, err)
		return
	}
	serveMediaFile(w, r, h.images, key)
}

func serveMediaFile(w http.ResponseWriter, r *http.Request, images ImageReader, key string) {
	file, err := images.Open(key)
	if errors.Is(err, fs.ErrNotExist) {
		writeError(w, r, usecase.ErrNotFound)
		return
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeError(w, r, err)
		return
	}

	switch {
	case strings.HasSuffix(key, ".jpg"):
		w.Header().Set("Content-Type", "image/jpeg")
	case strings.HasSuffix(key, ".gif"):
		w.Header().Set("Content-Type", "image/gif")
	case strings.HasSuffix(key, ".png"):
		w.Header().Set("Content-Type", "image/png")
	case strings.HasSuffix(key, ".webp"):
		w.Header().Set("Content-Type", "image/webp")
	case strings.HasSuffix(key, ".glb"):
		w.Header().Set("Content-Type", "model/gltf-binary")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, key, info.ModTime(), file)
}

func paginatedQuery(r *http.Request) (url.Values, usecase.Page, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, usecase.Page{}, usecase.ErrInvalidInput
	}
	var page usecase.Page
	if query.Has("limit") {
		page.Limit, err = strconv.Atoi(query.Get("limit"))
		if err != nil || page.Limit < 1 || page.Limit > 100 {
			return nil, usecase.Page{}, usecase.ErrInvalidInput
		}
	}
	if query.Has("offset") {
		page.Offset, err = strconv.Atoi(query.Get("offset"))
		if err != nil || page.Offset < 0 {
			return nil, usecase.Page{}, usecase.ErrInvalidInput
		}
	}
	return query, page, nil
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, message := http.StatusInternalServerError, "internal server error"
	var maxErr *http.MaxBytesError
	switch {
	case errors.Is(err, usecase.ErrBiographyEvent):
		status, message = http.StatusBadRequest, "biography event must be a published event article"
	case errors.Is(err, localmedia.ErrInvalidModel):
		status, message = http.StatusBadRequest, "expected a valid GLB 2.0 model with embedded assets"
	case errors.Is(err, localmedia.ErrInvalidImage):
		status, message = http.StatusBadRequest, "unsupported or damaged image"
	case errors.Is(err, usecase.ErrInvalidInput), errors.Is(err, domain.ErrInvalidArticleKind),
		errors.Is(err, domain.ErrArticleIdentity), errors.Is(err, domain.ErrInvalidMapCoordinates),
		errors.Is(err, domain.ErrReviewNoteRequired):
		status, message = http.StatusBadRequest, "invalid request"
	case errors.Is(err, usecase.ErrUnauthenticated):
		status, message = http.StatusUnauthorized, "authentication required or credentials invalid"
	case errors.Is(err, usecase.ErrForbidden):
		status, message = http.StatusForbidden, "access forbidden"
	case errors.Is(err, usecase.ErrNotFound):
		status, message = http.StatusNotFound, "resource not found"
	case errors.Is(err, usecase.ErrConflict):
		status, message = http.StatusConflict, "article revision changed"
	case errors.Is(err, usecase.ErrDraftKindInUse):
		status, message = http.StatusConflict, "draft type is used by other articles"
	case errors.Is(err, domain.ErrInvalidTransition):
		status, message = http.StatusConflict, "article status does not allow this action"
	case errors.As(err, &maxErr), errors.Is(err, localmedia.ErrImageTooLarge), errors.Is(err, localmedia.ErrModelTooLarge):
		status, message = http.StatusRequestEntityTooLarge, "request body too large"
	case errors.Is(err, errUnsupportedMediaType):
		status, message = http.StatusUnsupportedMediaType, "unsupported request content type"
	default:
		slog.ErrorContext(r.Context(), "HTTP request failed", "path", r.URL.Path, "error", err)
	}
	writeJSON(w, status, errorResponse{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
