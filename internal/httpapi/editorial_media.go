package httpapi

import (
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/localmedia"
	"runeterra-wiki/internal/usecase"
)

type storedMedia struct {
	ID             domain.MediaID   `json:"id"`
	Kind           domain.MediaKind `json:"kind"`
	Title          string           `json:"title"`
	SourceURL      string           `json:"source_url"`
	YouTubeVideoID string           `json:"youtube_video_id,omitempty"`
}

func (h editorialHandler) uploadImage(w http.ResponseWriter, r *http.Request, user usecase.User) {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "multipart/form-data" {
		writeError(w, r, errUnsupportedMediaType)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, localmedia.MaxImageBytes+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if !errors.As(err, &maxErr) {
			err = usecase.ErrInvalidInput
		}
		writeError(w, r, err)
		return
	}
	defer r.MultipartForm.RemoveAll()
	if len(r.MultipartForm.File["file"]) != 1 {
		writeError(w, r, usecase.ErrInvalidInput)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer file.Close()
	asset, err := h.service.UploadImage(r.Context(), user.Role, h.images, r.PostForm.Get("title"), r.PostForm.Get("source_url"), file)
	writeStoredMedia(w, r, http.StatusCreated, asset, err)
}

func (h editorialHandler) addYouTube(w http.ResponseWriter, r *http.Request, user usecase.User) {
	var input struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	if err := readJSON(w, r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	asset, err := h.service.RegisterMedia(r.Context(), user.Role, domain.MediaAsset{
		Kind: domain.MediaYouTube, Title: input.Title, YouTubeVideoID: videoIDFromURL(input.URL),
	})
	writeStoredMedia(w, r, http.StatusOK, asset, err)
}

func videoIDFromURL(raw string) string {
	link, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || link.Scheme != "https" || link.User != nil {
		return ""
	}
	path := strings.Trim(link.Path, "/")
	switch strings.ToLower(link.Host) {
	case "youtu.be":
		return path
	case "youtube.com", "www.youtube.com", "m.youtube.com":
		if path == "watch" {
			return link.Query().Get("v")
		}
		section, id, _ := strings.Cut(path, "/")
		switch section {
		case "shorts", "embed", "live":
			return id
		}
	}
	return ""
}

func writeStoredMedia(w http.ResponseWriter, r *http.Request, status int, asset domain.MediaAsset, err error) {
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, status, storedMedia{
		ID: asset.ID, Kind: asset.Kind, Title: asset.Title, SourceURL: asset.SourceURL, YouTubeVideoID: asset.YouTubeVideoID,
	})
}
