package httpapi

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"strconv"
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

func (h editorialHandler) attachment(w http.ResponseWriter, r *http.Request, user usecase.User) {
	id, asset, err := h.findAttachment(r, user)
	if err != nil {
		writeError(w, r, err)
		return
	}
	response := struct {
		storedMedia
		ImageURL string `json:"image_url,omitempty"`
		ModelURL string `json:"model_url,omitempty"`
	}{storedMedia: storedMediaResponse(asset)}
	fileURL := fmt.Sprintf("%s/%d/media/%d/file", editorialArticles, id, asset.ID)
	switch asset.Kind {
	case domain.MediaImage:
		response.ImageURL = fileURL
	case domain.MediaModel:
		response.ModelURL = fileURL
	}
	writeJSON(w, http.StatusOK, response)
}

func (h editorialHandler) attachmentFile(w http.ResponseWriter, r *http.Request, user usecase.User) {
	_, asset, err := h.findAttachment(r, user)
	if err == nil && asset.Kind == domain.MediaYouTube {
		err = usecase.ErrNotFound
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	serveMediaFile(w, r, h.images, asset.StorageKey)
}

func (h editorialHandler) findAttachment(r *http.Request, user usecase.User) (domain.ArticleID, domain.MediaAsset, error) {
	id, err := articleID(r)
	if err != nil {
		return 0, domain.MediaAsset{}, err
	}
	mediaID, err := strconv.ParseInt(r.PathValue("mediaID"), 10, 64)
	if err != nil {
		return 0, domain.MediaAsset{}, usecase.ErrInvalidInput
	}
	asset, err := h.service.Attachment(r.Context(), user.Role, id, domain.MediaID(mediaID))
	return id, asset, err
}

func (h editorialHandler) uploadFile(kind domain.MediaKind) func(http.ResponseWriter, *http.Request, usecase.User) {
	limit := int64(localmedia.MaxImageBytes)
	if kind == domain.MediaModel {
		limit = localmedia.MaxModelBytes
	}
	return func(w http.ResponseWriter, r *http.Request, user usecase.User) {
		contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || contentType != "multipart/form-data" {
			writeError(w, r, errUnsupportedMediaType)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit+(64<<10))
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
		title, source := r.PostForm.Get("title"), r.PostForm.Get("source_url")
		var asset domain.MediaAsset
		if kind == domain.MediaModel {
			asset, err = h.service.UploadModel(r.Context(), user.Role, h.images, title, source, file)
		} else {
			asset, err = h.service.UploadImage(r.Context(), user.Role, h.images, title, source, file)
		}
		writeStoredMedia(w, r, http.StatusCreated, asset, err)
	}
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
	writeJSON(w, status, storedMediaResponse(asset))
}

func storedMediaResponse(asset domain.MediaAsset) storedMedia {
	return storedMedia{
		ID: asset.ID, Kind: asset.Kind, Title: asset.Title, SourceURL: asset.SourceURL, YouTubeVideoID: asset.YouTubeVideoID,
	}
}
